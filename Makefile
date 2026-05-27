.PHONY: all vault gallerify app tidy

all: vault gallerify

vault:
	$(MAKE) -C cloudify-vault build

gallerify:
	$(MAKE) -C gallerify build

app:
	cd cloudify_app && flutter pub get

tidy:
	$(MAKE) -C cloudify-vault tidy
	$(MAKE) -C gallerify tidy
	cd cloudify_app && flutter pub upgrade

vault-run:
	$(MAKE) -C cloudify-vault run

gallerify-serve:
	cd gallerify && go run ./cmd/gallerify serve

git-init:
	git init
	git add .
	git commit -m "initial cloudify monorepo"
