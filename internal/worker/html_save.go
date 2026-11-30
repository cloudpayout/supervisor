package worker

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// BundleManifest is stored as manifest.json inside an HTML page bundle (022).
type BundleManifest struct {
	PageURL    string   `json:"page_url"`
	SavedAt    string   `json:"saved_at"`
	FrameFiles []string `json:"frame_files"`
}

type pageSnapshot struct {
	Href   string     `json:"href"`
	HTML   string     `json:"html"`
	Frames []string   `json:"frames"`
	Assets []assetRef `json:"assets"`
}

type assetRef struct {
	Raw string `json:"raw"`
	Abs string `json:"abs"`
}

type fetchedAsset struct {
	URL string `json:"url"`
	B64 string `json:"b64"`
}

const collectJS = `(() => {
  const href = location.href;
  const html = document.documentElement ? document.documentElement.outerHTML : "";
  const frames = [];
  const assets = [];
  const seen = new Set();
  function abs(u) {
    try { return new URL(u, location.href).href; } catch (e) { return ""; }
  }
  function collectAssets(doc) {
    if (!doc) return;
    let nodes;
    try { nodes = doc.querySelectorAll("link[href], script[src], img[src], source[src]"); }
    catch (e) { return; }
    nodes.forEach((el) => {
      const raw = el.getAttribute("href") || el.getAttribute("src") || "";
      const u = abs(raw);
      if (!u || seen.has(u)) return;
      if (!u.startsWith("http:") && !u.startsWith("https:")) return;
      seen.add(u);
      assets.push({ raw, abs: u });
    });
  }
  function walk(frameEl, depth) {
    if (!frameEl || depth > 8) return;
    let doc = null;
    try { doc = frameEl.contentDocument; } catch (e) { return; }
    if (!doc || !doc.documentElement) return;
    frames.push(doc.documentElement.outerHTML || "");
    collectAssets(doc);
    let nested;
    try { nested = doc.querySelectorAll("iframe"); } catch (e) { return; }
    nested.forEach((f) => walk(f, depth + 1));
  }
  collectAssets(document);
  document.querySelectorAll("iframe").forEach((f) => walk(f, 1));
  return { href, html, frames, assets };
})()`

// CollectHTMLBundle reads the current tab into a tar page bundle (022 FR-001, FR-005, FR-005a).
// Failed asset downloads are omitted. The caller must bound ctx so the browser context is not cancelled.
func CollectHTMLBundle(ctx context.Context) ([]byte, error) {
	snap, err := chromedp.Run(ctx, chromedp.Evaluate[pageSnapshot](collectJS))
	if err != nil {
		return nil, fmt.Errorf("document unreadable: %w", err)
	}
	if strings.TrimSpace(snap.HTML) == "" {
		return nil, fmt.Errorf("document unreadable")
	}
	files := map[string][]byte{}
	html := snap.HTML
	frameHTML := append([]string(nil), snap.Frames...)
	if len(snap.Assets) > 0 {
		urls := make([]string, 0, len(snap.Assets))
		for _, a := range snap.Assets {
			if len(urls) >= 32 {
				break
			}
			urls = append(urls, a.Abs)
		}
		got := fetchAssets(ctx, urls)
		byAbs := map[string]string{}
		for _, item := range got {
			if item.B64 == "" {
				continue
			}
			raw, decErr := base64.StdEncoding.DecodeString(item.B64)
			if decErr != nil || len(raw) == 0 {
				continue
			}
			name := assetFileName(item.URL)
			files["assets/"+name] = raw
			byAbs[item.URL] = "assets/" + name
		}
		html = rewriteRefs(html, snap.Assets, byAbs)
		for i := range frameHTML {
			frameHTML[i] = rewriteRefs(frameHTML[i], snap.Assets, byAbs)
		}
	}
	var frames []string
	for i, body := range frameHTML {
		name := fmt.Sprintf("frames/%03d.html", i+1)
		files[name] = []byte(body)
		frames = append(frames, name)
	}
	files["index.html"] = []byte(html)
	man := BundleManifest{
		PageURL:    snap.Href,
		SavedAt:    time.Now().Format(time.RFC3339),
		FrameFiles: frames,
	}
	raw, err := json.Marshal(man)
	if err != nil {
		return nil, err
	}
	files["manifest.json"] = raw
	return encodeBundle(files)
}

func fetchAssets(ctx context.Context, urls []string) []fetchedAsset {
	payload, err := json.Marshal(urls)
	if err != nil {
		return nil
	}
	js := `(async () => {
	  const urls = ` + string(payload) + `;
	  const out = [];
	  for (const u of urls) {
	    try {
	      const r = await fetch(u);
	      if (!r.ok) { out.push({url:u, b64:""}); continue; }
	      const buf = await r.arrayBuffer();
	      if (buf.byteLength > 524288) { out.push({url:u, b64:""}); continue; }
	      const bytes = new Uint8Array(buf);
	      let binary = "";
	      for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
	      out.push({url:u, b64:btoa(binary)});
	    } catch (e) {
	      out.push({url:u, b64:""});
	    }
	  }
	  return out;
	})()`
	got, err := chromedp.Run(ctx, chromedp.Evaluate[[]fetchedAsset](js, chromedp.EvalAwaitPromise))
	if err != nil {
		return nil
	}
	return got
}

func rewriteRefs(html string, refs []assetRef, saved map[string]string) string {
	for _, ref := range refs {
		rel, ok := saved[ref.Abs]
		if !ok || ref.Raw == "" || len(ref.Raw) < 2 {
			continue
		}
		html = strings.ReplaceAll(html, ref.Raw, rel)
	}
	return html
}

func assetFileName(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	ext := ".bin"
	base := path.Base(strings.Split(rawURL, "?")[0])
	if i := strings.LastIndex(base, "."); i >= 0 && i < len(base)-1 && len(base)-i <= 8 {
		ext = strings.ToLower(base[i:])
	}
	var b strings.Builder
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		ext = ".bin"
	} else {
		ext = b.String()
	}
	return fmt.Sprintf("%x%s", sum[:8], ext)
}

func encodeBundle(files map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	dirs := []string{"frames/", "assets/"}
	for _, dir := range dirs {
		if err := tw.WriteHeader(&tar.Header{Name: dir, Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
			return nil, err
		}
	}
	order := []string{"index.html", "manifest.json"}
	for name := range files {
		if strings.HasPrefix(name, "frames/") || strings.HasPrefix(name, "assets/") {
			order = append(order, name)
		}
	}
	seen := map[string]bool{}
	for _, name := range order {
		body, ok := files[name]
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > maxBundle {
		return nil, fmt.Errorf("bundle too large")
	}
	return buf.Bytes(), nil
}
