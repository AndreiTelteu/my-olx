# ADR-002: Izolarea scraper-ului și riscul ToS/anti-bot

- **Stare:** acceptat
- **Data:** 2026-11-29
- **Etapa:** 1 (decizie); implementare etapa 2

## Context

Aplicația navighează conținut public de pe olx.ro prin scraping HTML în
timp real. Termenii de utilizare ai olx.ro pot interzice accesul
automatizat; site-ul folosește măsuri anti-bot (inclusiv CAPTCHA).
Brief-ul cere: fără ocolirea CAPTCHA/anti-bot, fără rotirea de proxy-uri,
documentare onestă a riscului.

## Decizie

1. **Izolare strictă**: tot codul HTTP/HTML rămâne în `internal/olx`
   (`client`, `parser`). UI-ul (`internal/ui`) nu face HTTP niciodată;
   comunicarea trece prin tipurile din `internal/olx/models`.
2. **Poziționare onestă**: OLX Native accesează pagini HTML publice în
   numele utilizatorului, cu ritm de navigare umană (rate limit),
   User-Agent onest care identifică aplicația, fără bypass CAPTCHA și
   fără proxy-uri rotative. Dacă olx.ro răspunde cu anti-bot/CAPTCHA,
   funcționalitatea respectivă **se oprește** și UI-ul informează
   utilizatorul; nu se încearcă ocolirea.
3. **Riscul este declarat, nu ascuns**: README și acest ADR afirmă că
   termenii olx.ro pot interzice accesul automatizat; utilizarea este
   decizia utilizatorului. Proiectul nu distribuie functionalități
   care maschează originea cererilor.
4. **Testare fără live**: `go test ./...` nu face cereri către olx.ro.
   Parsarea se testează pe fixture-uri golden în `testdata/`, capturate
   din HTML real în etapa 2. Testele live (dacă vor exista) sunt
   opt-in prin build tag explicit, niciodată implicite.

## Consecințe

- Etapa 2 trebuie să definească regulile clientului: rate limit,
  timeout-uri, retry limitat, anulare prin context.
- Orice necesitate de „mai mult acces” (ex. headless browser, încălcarea
  rate limit) este escaladată managerului, nu implementată discrețional.
