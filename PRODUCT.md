# PRODUCT.md — My OLX

## Ce este

My OLX este o aplicație desktop pentru Windows: un strat de navigare
peste olx.ro, construit cu Wails v3 (Go + WebView2) și un frontend
SolidJS. Utilizatorul caută, răsfoiește și deschide anunțuri OLX
reale, în tab-uri interne, cu filtre, favorite reale (de cont și
locale), urmărirea prețului cu istoric de modificări și sesiune
protejată persistentă.

## Publicul și scena reală

Persoane din România care vând și cumpără second-hand (electronice,
auto, imobiliare, mobilă) și folosesc OLX intensiv — adesea zilnic, în
session lungi de comparare. Lucrează pe desktop Windows, cu mouse și
tastatură, des în paralel cu altă muncă. Succesul arată așa: găsesc
anunțul, îl compar, îl salvează, revin mâine exact unde au rămas.

## Mecanismul unic

Tot ce vede utilizatorul e **real și onest**: rezultate reale de pe
olx.ro, prețuri exacte, favorite de cont reale, stări de eroare
adevărate (CAPTCHA/anti-bot/rate-limit raportate onest, nu ascunse),
zero conținut fals sau simulat. Onestitatea e trăsătura de produs, nu
un detaliu de implementare.

## Modul de suprafață (surface mode)

**Operate.** Utilizatorul caută și compară — scanabilitate, densitate
informativă, consistență și viteza acțiunilor repetate (căutare →
filtrare → deschidere anunț) îl întrec pe expresivitate. Brandul trăiește
în precizia detaliilor: tab-uri interne, marker-e discrete „Promovat”,
meta-date onest etichetate, graficul de preț discreet în lista de
favorite.

## Principii de produs (din AGENTS.md, valabile și pentru design)

1. **Onestitate vizuală**: dacă o funcție nu e implementată, UI-ul
   spune asta; nicio stare falsă (fără favorite false, fără login fals).
2. **Persistență totală**: tab-uri, istoric, scroll, geometria
   ferestrei și istoricul de preț al anunțurilor urmărite
   supraviețuiesc restartului — designul nu trebuie să frângă
   niciodată fluxul „revin exact unde am rămas”.
3. **Fără abuz**: aplicația se oprește onest la protecții anti-bot;
   designul nu prezintă niciodată blocarea ca eșec propriu.

## Direcție de design (brief-ul utilizatorului, dec 2025)

Redesign complet, de la zero, al direcției vizuale. Cerințe fixate de
utilizator: **temă exclusiv neagră (dark-only, fără variantă albă)**,
**industry standard** — curat, business, frumos, elegant, utility.
Restul deciziilor de world aparțin echipei de design; utilizatorul a
lucrat AFK și a cerut explicit parcurgerea completă fără input.

## Angajament de brand (standing preference, ales de utilizator)

Lumea vizuală = **The category standard** („Night Standard", standing
exit din runda Impeccable; user-locked): aplicația business dark
standard executată impecabil, craft bar **Linear + Raycast + Notion
dark**. Constrângeri fixate păstrate: **temă exclusiv neagră
(dark-only)**, industry standard, curat, business, frumos, elegant,
utility; copy onest în română; conținut și funcții păstrate. **Accent
non-verde-OLX reconsiderat și păstrat `#2563EB`**. Nicio lume
alternativă; refinement vs redesign se decide per cerere. Detalii
complete în DESIGN.md (world: night-standard).

## Assumptions (etichetate — deduse, nu confirmate)

- „Industry standard” = limbajul vizual al desktop-apps business de top
  (IDE-uri mature, tool-uri de date, clients de mail/browsing): suprafețe
  layerate pe neagră, contrast controlat, tipografie discretă, accente
  unice și foarte economice.
- Utilizatorul preferă un accent NON-verde-OLX pentru că a cerut o
  direcție „de la 0” — accentul e un albastru rece, utilitar (#2563EB,
  contrast AA pe butonul primar), nu un port al verdelui OLX web.
- Numele „My OLX” și rolul funcțional rămân; doar lumea vizuală e
  înlocuită. Conținutul, copy-ul onest în română și structura funcțională
  (tab-uri, filtre, favorite, cont) sunt adevăr de produs — se păstrează.
