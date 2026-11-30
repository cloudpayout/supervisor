# Feature Specification: HTML Page Save CLI

**Feature Branch**: `feature/html-command`

**Feature Directory**: `specs/022-html-command`

**Created**: 2026-11-29

**Status**: Draft

**Input**: User description: "a new command `html <instance-id>` to download the current html of the page where the instance is in that moment. Optional output location is given with `-o` or `--output` (relative or absolute path). By default the html file is written in the current directory. The filename is the domain."

## Clarifications

### Session 2026-11-29

- Q: When the host-based `.html` file already exists in the target output directory (repeat save or two instances on the same host), what should the command do? → A: Disambiguate — if the host-based name exists, write to a new unused name (e.g. timestamp suffix) and print that path; do not overwrite.
- Q: When saving a page, how should iframe HTML and linked assets (styles, scripts, images) be written to disk? → A: Host-named folder per save — a directory per save containing `index.html`, a `frames/` subfolder (one file per accessible iframe, including nested), and an `assets/` subfolder (downloaded linked resources); stdout prints the folder path.
- Q: If some same-origin linked assets fail to download but the main `index.html` and readable iframes were captured, should the command still exit successfully? → A: Best-effort assets — succeed when `index.html` and the bundle layout are complete; include each asset that downloads; omit failures without failing the command or printing asset skip messages.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Save the current page source (Priority: P1)

An operator who already started a browser instance needs a copy of the HTML document that instance is showing right now, including embedded frames and retrievable page resources, without stopping the run or opening developer tools. They pass the instance ID that `start` printed and `status` lists.

**Why this priority**: Saving page HTML is the feature. Without a successful dump of a running instance’s active document and related artifacts, nothing else matters.

**Independent Test**: Start one instance, navigate it to a page with a recognizable host (or leave it on the default blank page), run `html` with that ID, and confirm a new host-named folder appears with `index.html`, the command exits successfully, stdout lists the folder path, and a following status check still lists the same instance as running.

**Acceptance Scenarios**:

1. **Given** a browser instance that status shows as running and is displaying a page with a normal `https` URL host, **When** the operator runs the html command with that instance ID and neither `-o` nor `--output`, **Then** within **15** seconds the system creates one host-named directory in the current directory containing at least `index.html` with that page’s main document markup, **and** prints that directory’s path as a single line, and exits successfully.
2. **Given** a page with same-origin or otherwise readable iframes, **When** the operator saves HTML, **Then** the resulting folder contains a `frames/` subfolder with one HTML file per accessible iframe document (including nested frames) and the main `index.html` still reflects the top-level document.
3. **Given** a page that references styles, scripts, or images the instance can retrieve at save time, **When** the operator saves HTML, **Then** the command exits successfully, the resulting folder contains an `assets/` subfolder with every resource that actually downloaded, and omitted failed downloads do not cause failure.
4. **Given** a page where some same-origin linked assets fail to download while the main document and readable iframes are captured, **When** the operator saves HTML, **Then** the command exits successfully, `index.html` and captured frames are present, `assets/` contains only successful downloads, and stdout still prints only the bundle folder path.
5. **Given** a successful save, **When** the operator checks status and the instance record, **Then** the instance is still running with the same owner and browser process as before the save, it is still on the same page URL, and it was not stopped, navigated, resized, or replaced solely to obtain the HTML.
6. **Given** two running instances on different pages or hosts, **When** the operator saves HTML from each by its own ID, **Then** both commands succeed and each folder reflects that instance’s own documents, frames, and assets.
7. **Given** a running instance on a host whose save folder name is already present in the output directory from an earlier save, **When** the operator runs the html command again without changing parent directory, **Then** the command succeeds, creates a new disambiguated host-named folder (see FR-008), leaves the earlier folder unchanged, and prints the new folder path.
8. **Given** the operator asks for command help, **When** help is shown, **Then** it describes the `html` command, the required instance ID, the optional `-o` / `--output` parent directory, the host-based folder naming rule, bundle layout (`index.html`, `frames/`, `assets/`), best-effort asset capture, and disambiguated folder names when a same-name folder already exists.

---

### User Story 2 - Refuse a save that cannot succeed (Priority: P1)

An operator or script may pass a missing, unknown, or not-yet-running ID, or an output location that cannot be used. The command must fail clearly and must not leave a bundle that looks like a successful save.

**Why this priority**: A misleading or partial bundle is worse than no bundle. Scripts need a failure they can tell apart from success.

**Independent Test**: Run the command with no ID, with an unknown ID, with a non-running instance, and with an unusable output directory. Confirm each attempt fails, explains why, and does not present an incomplete bundle as success.

**Acceptance Scenarios**:

1. **Given** the command is run with no instance ID, with more than one positional argument, or with a blank instance ID, **When** the command runs, **Then** it does not prompt for input, does not create a save folder, explains that usage is invalid, and fails as a usage error.
2. **Given** an instance ID that status does not list, including an instance that was stopped and removed, **When** the operator runs the html command with that ID, **Then** the command fails, reports that the instance was not found, creates no save folder, and does not change any other instance.
3. **Given** a tracked row that status shows as not yet running, or any other tracked row whose state is not running, **When** the operator runs the html command with that ID, **Then** the command fails, reports that the instance is not running, creates no save folder, and does not stop or alter other instances.
4. **Given** a save that cannot be finished within the time budget (the instance disappears, the main document cannot be read, or the bundle cannot be written), **When** the command ends, **Then** it fails, does not report success, and does not leave a partial host-named folder presented as a complete save.

---

### User Story 3 - Choose where the file is saved (Priority: P2)

An operator or script needs the save folder created under a chosen parent directory instead of the process current directory.

**Why this priority**: The default location is enough to capture a page once. Choosing a parent directory matters when a person or script must drop artifacts in a known place.

**Independent Test**: Save HTML from a running instance with `-o` using an explicit relative and then absolute parent directory path. Confirm the host-named folder is created inside that parent, stdout prints that folder path, and the instance stays running.

**Acceptance Scenarios**:

1. **Given** a running instance and a parent directory path that exists and is writable, **When** the operator runs `html <instance-id> -o <path>` (or `--output`), **Then** the host-named save folder is created only inside that parent directory, the printed path is the full path to that folder, and no extra default folder is created in the current directory.
2. **Given** the chosen parent path does not exist, is not a directory, or cannot be written, **When** the operator runs the html command with `-o` / `--output` set to that path, **Then** the command fails, does not overwrite unrelated files, and does not report success.
3. **Given** a host-named folder already exists in the chosen parent directory, **When** the operator runs the html command with `-o` / `--output`, **Then** the command succeeds using a disambiguated folder name in that parent, does not modify the existing folder, and prints the path of the new folder.
4. **Given** the operator asks for html help, **When** help is shown, **Then** it describes `--output` and `-o` as the parent directory, states that the path may be relative or absolute, and does not ask the operator to type an ID on standard input.

---

### Edge Cases

- The command never reads standard input and never asks the operator to type an ID.
- A whitespace-only instance ID is treated as a missing ID and fails as a usage error.
- The bundle captures the active main document in `index.html`, readable iframe documents under `frames/`, and linked resources that successfully download into `assets/`. Cross-origin iframe documents or assets the session cannot read are omitted without failing the save.
- Individual same-origin asset download failures are omitted from `assets/` without failing the save and without extra stderr listing skipped assets; success requires `index.html`, the bundle directory layout, and captured frames when readable.
- The `assets/` subfolder MAY be empty when no resource downloads succeed; that is still a successful save if `index.html` is written.
- Pages without a conventional host in the URL (for example `about:blank`) use the fallback folder name `document` in the target parent directory.
- Host names that are not safe as single directory name segments on the operator’s platform are transformed to a safe form while remaining recognizable (for example `:` and `/` replaced).
- Non-default URL ports appear in the folder name when they are part of the page URL host (for example `example.com-8443`).
- Repeating a save in the same second still produces a new folder when the host-based name is already taken, by choosing another unused disambiguated folder name.
- Two running instances on the same host saving into the same parent directory each succeed; the first uses the host-based folder name and the second uses a disambiguated name unless saved later when another disambiguated name is required.
- Saving HTML from one instance while another command stops it ends in one clear outcome: a complete bundle from before the stop, or a failure with no bundle presented as success. The html command does not itself stop the instance.
- The bundle may contain whatever the page shows, including sensitive information in scripts or responses. The command does not redact, strip scripts, or upload the bundle.
- The command returns the shell either with a finished bundle or with a failure. It does not hold the terminal open for monitoring.
- Choosing among multiple browser tabs and platforms other than Linux and WSL2 are out of scope, consistent with the existing operator surface.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST provide an `html` command that saves a **page bundle** from a running browser instance identified by its instance ID: the main document HTML, accessible iframe document HTML, and linked resources the instance can retrieve at save time.
- **FR-002**: The command MUST take exactly one positional argument (the instance ID) and MUST NOT prompt on standard input.
- **FR-003**: The command MUST accept an optional parent output directory through `-o` or `--output` (relative or absolute). When the flag is omitted, the parent directory MUST be the process current working directory.
- **FR-004**: When the instance ID is missing, blank, or when more than one positional argument is given, the command MUST fail as a usage error and MUST NOT create a save folder.
- **FR-005**: On success, the command MUST create exactly one host-named directory under the parent output directory and MUST populate it with: (1) `index.html` containing the active main document’s markup at save time, (2) a `frames/` subdirectory with one HTML file per accessible iframe document (including nested frames), using stable relative names within `frames/`, and (3) an `assets/` subdirectory holding each linked resource that successfully downloads; resources that fail to download MUST be omitted without failing the command. Saved HTML MUST use relative references to included assets where those files exist in the bundle. The command MUST print only the save directory’s path as a single line on stdout and MUST exit successfully.
- **FR-005a**: Failure to download one or more linked assets MUST NOT by itself cause a failed exit when `index.html` is written and the bundle directory structure is created. The command MUST NOT print per-asset skip messages on stderr for omitted assets.
- **FR-006**: The save directory name MUST be derived from the page URL’s host name in lowercase, with non-default port encoded in the name when present and characters unsafe for directory names on the operator platform replaced with safe substitutes. When no host can be determined, the directory name MUST be `document`.
- **FR-007**: A successful save MUST leave the instance running and MUST NOT navigate, click, resize, stop, or otherwise change that instance except to read documents and retrieve resources needed for the bundle.
- **FR-008**: When a host-named save directory already exists in the parent output directory, the command MUST NOT overwrite it. The command MUST create another unused directory name in the same parent by appending a local timestamp suffix in the form `-YYYYMMDD-HHMMSS` (for example `example.com-20261129-180000`), trying successive suffixes if needed until an unused name is found, MUST leave existing directories unchanged, and on success MUST print the path of the directory actually created.
- **FR-009**: When the parent output path does not exist, is not a directory, or is not writable, the command MUST fail without creating or truncating unrelated content.
- **FR-010**: When no tracked row exists for the ID, the command MUST report that the instance was not found. When a tracked row exists but its state is not running, the command MUST report that the instance is not running. Both cases MUST NOT create a save folder and MUST NOT change other instances.
- **FR-011**: When the save cannot be completed within the time budget, the command MUST fail, MUST NOT report success, and MUST NOT leave a partial host-named directory presented as a complete bundle.
- **FR-012**: The command MUST finish with success or failure within **15** seconds for a single instance on a typical page, rather than holding the terminal until the operator interrupts it.
- **FR-013**: Operator help MUST describe the `html` command, the required instance ID, the optional `-o` / `--output` parent directory, the default parent directory, the host-based folder naming rule, bundle layout, best-effort asset capture (including that failed downloads are omitted), omitted cross-origin frames or assets, and disambiguated folder names when a same-name directory already exists.

### Key Entities

- **Instance**: An existing supervised browser session with a stable ID. Only an instance that is running can be saved. The ID is the same value `start` prints and `status` lists.
- **Page bundle**: One host-named directory produced by one command invocation, containing `index.html`, zero or more iframe HTML files under `frames/`, and zero or more resource files under `assets/`, associated with one instance and one save moment.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In at least **95** of **100** trials with a running instance on a page with a normal URL host, the operator receives a page bundle whose `index.html` reflects that page’s main document and the shell returns within **15** seconds.
- **SC-002**: **100%** of invocations that do not pass exactly one instance ID as the sole positional argument fail as a usage error and create no save folder.
- **SC-003**: After every successful save in a **20**-trial check, the same instance still appears as running with the same owner and browser process, and it is still on the same page URL as before the save.
- **SC-004**: **100%** of attempts against an unknown ID or a non-running tracked instance create no save folder and report the correct refusal reason.
- **SC-005**: When the operator supplies a writable parent directory via `-o` or `--output`, the save folder appears only under that parent with the host-based name, the printed path matches that folder, and no duplicate default folder appears in the current directory.
- **SC-006**: When a host-named save folder already exists in the parent directory, **100%** of save attempts succeed without modifying the existing folder, each creating a distinct disambiguated folder and printing its path.
- **SC-007**: In **10** trials on pages that include at least one readable iframe and one linked resource the instance can fetch, **10** of **10** bundles include a non-empty `frames/` entry without failing the save.
- **SC-008**: In **10** trials where at least one same-origin linked asset fails to download while the main document is captured, **10** of **10** commands still exit successfully with a complete `index.html` and bundle layout.

## Assumptions

- The command name is `html`. Invocation shape is `html <instance-id>` with optional `-o` / `--output` parent directory, matching the flag style used by `screenshot`.
- "Running" matches what `status` shows as running. An instance that is still starting cannot be saved.
- The optional `-o` / `--output` value is the **parent** directory into which the host-named save folder is created, not a path to `index.html` itself.
- The document is the same worker tab Supervisor already uses for other per-instance operations; multi-tab selection is out of scope until a later spec adds tabs.
- Text encoding is UTF-8 where applicable; no automatic pretty-printing is required.
- A missing instance is a failure for this command, consistent with `screenshot`, because there is no page to save.
- Usage errors stay distinct from save failures so a script can tell a bad invocation from an instance that could not be read.
- The bundle is ordinary operator output. Supervisor does not store a history, redact content, or send the bundle anywhere.
- Collision handling matches the spirit of `screenshot` default naming: repeats must not destroy prior artifacts, but html keeps the domain visible in the folder name and only adds a suffix when the base host-based name is taken.
- `start`, `status`, `stop`, and `screenshot` keep their current behavior. Single-file-only export, batch export for all instances, and prompting for an ID are out of scope.