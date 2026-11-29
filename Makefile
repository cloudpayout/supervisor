# Build supervisor and provision chrome-headless-shell for headless runs.

SUPERVISOR := supervisor
MAIN_PKG   := ./cmd/supervisor
FETCH_SCRIPT := scripts/fetch-chrome-headless-shell.sh
CHROME_HEADLESS_SHELL := bin/chrome-headless-shell

.PHONY: all clean supervisor chrome-headless-shell

all: supervisor chrome-headless-shell

supervisor: go.mod
	go build -o $(SUPERVISOR) $(MAIN_PKG)

chrome-headless-shell: $(CHROME_HEADLESS_SHELL)

$(CHROME_HEADLESS_SHELL): $(FETCH_SCRIPT)
	chmod +x $(FETCH_SCRIPT)
	./$(FETCH_SCRIPT)

clean:
	rm -f $(SUPERVISOR)
