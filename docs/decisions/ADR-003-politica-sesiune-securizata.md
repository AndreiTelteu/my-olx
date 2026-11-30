# ADR-003: Politica sesiunii securizate (login OLX, favorite)

- **Stare:** acceptat
- **Data:** 2026-11-29
- **Etapa:** 1 (decizie); implementare etapa 3

## Context

MVP include login OLX cu sesiune persistentă și favorite reale. Cerințe:
fără stocarea parolelor; sesiunea trebuie să supraviețuiască restart-ului;
cod OS-specific izolat.

## Decizie

1. **Parola nu se stochează niciodată** — nici plaintext, nici hash, nici
   în configuri sau loguri. Loginul se face o singură dată în UI nativ.
2. **Persistăm doar sesiunea**: cookie-jar-ul rezultat după login este
   scris criptat la nivel de utilizator folosind **DPAPI pe Windows**
   (`CryptProtectData`, apelat din pachetul izolat OS-specific, în același
   stil ca `internal/winbounds`), în directorul de date al aplicației.
   Pe alte OS-uri: keychain/secret service (decizie la etapa de portare).
3. **Cookie-jar-ul nu intră în `workspace.json`.** Fișierul de sesiune
   e separat (`session.bin`, permisiuni restrânse), pentru ca starea de
   UI și secretul să nu partajeze mecanismul de salvare sau backup.
4. **Loguri fără secrete**: cookie-uri, tokenuri, antete de autentificare
   nu apar în jurnale; funcțiile de logging primesc doar câmpuri neutre.
5. **Expirare onestă**: la sesiune expirată aplicația cere re-login;
   nu se încearcă reînnoirea prin mijloace automate care ar putea fi
   considerate bypass (vezi ADR-002).

## Consecințe

- `internal/session` (etapa 3) deține HTTP cookie handling; `internal/ui`
  nu atinge cookie-uri niciodată.
- Ștergerea datelor utilizatorului (logout / „clear data”) trebuie să
  elimine și sesiunea criptată, nu doar workspace.json.
- Orice necesitate de a stoca altceva decât cookie-uri (parole, tokenuri
  long-lived) este escaladată — prin definiție interzisă.
