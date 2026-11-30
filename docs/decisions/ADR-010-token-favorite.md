# ADR-010: Token de acces lipit de utilizator, pentru favorite

- **Stare:** acceptat
- **Data:** 2026-11-30
- **Extinde:** ADR-003, ADR-005

## Context

olx.ro dă lista de favorite doar printr-un API care cere antetul
`authorization` (token de acces, valabil 15 minute). Cookie-urile nu
ajung. Vezi `docs/research/stage7-favorites-api.md`.

## Decizie

1. Utilizatorul poate lipi antetul din propriul browser. Token-ul se ține
   **numai în memorie**: pe disc rămân doar cookie-urile de sesiune.
2. Se trimite numai către gateway-ul GraphQL fix, fără redirecționări,
   fără cookie jar, cu User-Agent onest. Nu apare în loguri sau mesaje.
3. Un răspuns 401, 403 sau o pagină anti-bot oprește cererea și se spune.
4. Adăugarea și ștergerea (cerere explicită a utilizatorului,
   2026-11-30) folosesc apelurile REST citite din codul site-ului; o
   schimbare e arătată ca reușită doar după răspunsul olx.ro.

## Consecințe

După expirare sau repornire, utilizatorul lipește din nou antetele.
Reînnoirea automată nu este implementată.
