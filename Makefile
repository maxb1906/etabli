# Suite Établi — le dossier du projet contient une espace : tous les chemins
# sont cités et relatifs au Makefile.
SHELL      := /bin/bash
VERSION    ?= 1.0.0
DIST       := dist/windows-amd64
LDFLAGS    := -s -w -X main.version=$(VERSION)
GOFLAGS_W  := CGO_ENABLED=0 GOOS=windows GOARCH=amd64
# Disposition livrée : etabli.exe à la racine, les outils dans outils\.
# cible:dossier du paquet main (cible relative à $(DIST))
TOOLS      := etabli:console/cmd/etabli outils/baluchon:baluchon outils/equerre:equerre outils/purge:purge
# Loupe (suite Casse) et Feuillet (produit autonome) sont dans leurs propres
# dépôts ; les bundles de suite les prennent dans les dossiers voisins.

.PHONY: all fmt fmt-check vet vet-windows test test-race dist clean

all: fmt-check vet vet-windows test dist

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "Fichiers non formatés :"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

vet-windows:
	GOOS=windows GOARCH=amd64 go vet ./...
	GOOS=windows GOARCH=amd64 go vet -tags integration ./...

test:
	go test ./...

test-race:
	go test -race ./...

dist:
	@rm -r -f -- "./$(DIST)"
	@mkdir -p "$(DIST)/outils"
	@for t in $(TOOLS); do \
		name="$${t%%:*}"; dir="$${t##*:}"; \
		if [ -f "$$dir/main.go" ]; then \
			echo "==> $(DIST)/$$name.exe"; \
			$(GOFLAGS_W) go build -trimpath -tags desktop,production -ldflags "$(LDFLAGS)" -o "$(DIST)/$$name.exe" "./$$dir" || exit 1; \
		else echo "(absent) $$dir"; fi; \
	done
	@cp -f LICENSE "$(DIST)/LICENSE.txt"
	@mkdir -p "$(DIST)/profils" && cp -f equerre/profiles/examples/*.yaml "$(DIST)/profils/"
	@cp -f purge/internal/actions/vendors.yaml "$(DIST)/outils/vendors.exemple.yaml"
	@cd "$(DIST)" && (sha256sum etabli.exe outils/*.exe > SHA256SUMS 2>/dev/null || true)

clean:
	go clean ./...
	rm -r -f -- "./dist"
