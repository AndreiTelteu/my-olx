# ADR-009: Pagini memorate pentru taburile restaurate

- **Stare:** acceptat
- **Data:** 2026-11-30
- **Extinde:** ADR-004 (workspace-ul rămâne neschimbat)

## Context

La clic pe un tab utilizatorul vrea să vadă imediat ultima versiune a
paginii, cu o reîncărcare în fundal. După repornire, taburile aveau doar
URL-ul, deci afișau un ecran de încărcare.

## Decizie

Ultima versiune parsată a paginilor de căutare și de anunț se scrie în
`<date>/pages/<sha256(url)>.json` (atomic, maxim 100 de fișiere). Conține
doar date publice: fără cookie-uri, fără starea de favorit. Fișierele
ilizibile se șterg: sunt o copie, nu starea utilizatorului. Nu intră în
`workspace.json`.

Versiunea memorată se afișează cu proveniența ei (data preluării), apoi
se cere una nouă prin același client politicos (cache de 2 minute, ritm
de o cerere la 3 secunde). Dacă reîncărcarea eșuează, pagina rămâne și
eroarea se spune.

## Consecințe

- Mai multe cereri către olx.ro la comutarea între taburi, în limitele de
  mai sus; cele din coadă pot întârzia o căutare pornită de utilizator.
- Citirea la afișarea unui tab restaurat e sincronă (un fișier mic).

## Sesiune importată din browser (anexă la ADR-003 și ADR-005)

Utilizatorul poate lipi antetul `cookie`/`set-cookie` din propriul
browser. Cookie-urile se salvează doar prin `internal/session` (DPAPI).
Cookie-urile anti-bot (`datadome` etc.) și cele de analiză nu se importă;
User-Agent-ul rămâne cel onest. Contul e marcat confirmat doar dacă o
pagină olx.ro arată date de cont.
