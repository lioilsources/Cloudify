# ROADMAP — Cloudify

Monorepo: Flutter appka na upload souborů/galerií na UseNet se share-linkem + Go backend `cloudify-vault` + Go CLI `gallerify` (generátor galerie s 5 skiny)

Rozdíl mezi plánem a skutečným stavem k **31. 12. 2026**, ověřeno proti hlavní větvi repa. Co z repa ověřit nejde, je označené „neověřeno“.

## Stav

- Stav: spí (jen počáteční import a CLAUDE.md)
- Poslední commit 2026-06-30
- Sdílené balíčky: žádné; chybí Ol1n Pass, telemetrie, žádost o hodnocení

## Zbývá

- [ ] Stage 1 (vault, gallerify, appka, Makefile) označen v plánu jako hotový; end-to-end ověření (curl scénář z plánu) není v repu doloženo (neověřeno) (`zdroj: Prompts/01-cloudify-gallerify.md`)
- [ ] Obrazovka Library je placeholder (jen text, bez seznamu nahraných artefaktů) (`zdroj: cloudify_app/lib/modules/library/library_screen.dart`)
- [ ] Stage 2: platby (Stripe + NOWPayments), platební brána před vytvořením share tokenu, sloupec `payment_status` — záměrně mimo rozsah (`zdroj: plán „Stage 2“`)
- [ ] Testy: v Flutteru jen výchozí `widget_test.dart`, v Go žádné `_test.go` (`zdroj: git ls-tree`)

## Údržba

Po milníku odškrtni hotové, doplň nové a oprav datum. Podrobnosti patří do plánů, tady je jen výtah.
