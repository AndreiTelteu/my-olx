# ADR-011: Autentificare prin fereastră de browser

- **Stare:** acceptat (decizie utilizator, 2026-11-30)
- **Înlocuiește:** din ADR-003, interdicția de a stoca token-uri de lungă
  durată; din ADR-005, formularul de autentificare din aplicație.

## Context

Login-ul OLX e păzit de DataDome, iar un formular în aplicație nu poate
funcționa fără ocolirea lui (interzisă). Utilizatorul a ales o fereastră
Edge și păstrarea criptată a unui token de lungă durată.

## Decizie

1. Aplicația deschide Edge (sau Chrome) cu profil propriu în
   `<date>/browser-profile`, vizibil, cu port DevTools local ales de
   browser. Utilizatorul se autentifică singur; aplicația nu tastează, nu
   apasă și nu rezolvă nimic, și nu ascunde că fereastra e controlată.
2. Preia doar token-ul de acces trimis de site către OLX și token-ul de
   reînnoire (răspunsul `/token` sau localStorage pe pagini OLX).
3. Token-ul de reînnoire stă în `session.bin` (DPAPI); cel de acces doar
   în memorie. Reînnoirea: grant standard `refresh_token` către
   `login.olx.ro`/`auth.olx.ro`, fără redirecționări, cu User-Agent onest.
4. Refuzul (`invalid_grant`) șterge token-ul; alte erori și blocajele se
   raportează, fără ocolire.
5. „Ieși din cont” șterge sesiunea și profilul de browser.

## Riscuri și neverificat

- Cât e deschisă fereastra, alt program local ar putea folosi portul
  DevTools al acelui profil.
- Neverificat pe OLX real: dacă login-ul acceptă fereastra, unde ține
  site-ul token-ul de reînnoire și dacă reînnoirea e acceptată. Testele
  folosesc o pagină și un server locale.
