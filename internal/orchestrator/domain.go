// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Fachgebiete erkennen (spec/domains.md § 3): Eine Anfrage behält ihre
// Fähigkeit und bekommt höchstens ein Gebiet dazu. Eine reine Fachfrage
// (sonst general) geht an ein Fachmodell, wenn eines erreichbar ist; bei Code
// und Mathe steht das Gebiet vorerst nur in der Antwort.

// DomainNone: Der Client will keine Erkennung.
const DomainNone = "none"

// ErrUnknownDomain: Das genannte Fachgebiet hat keine gültige Form; das
// Gateway antwortet mit 400.
var ErrUnknownDomain = errors.New("fachgebiet ungültig")

var domainRe = regexp.MustCompile(`^domain(?:\.[a-z0-9][a-z0-9_-]{0,31}){1,4}$`)

// CleanDomain bringt ein Fachgebiet auf die Form domain.<gebiet>; „finance“
// ist erlaubt, none und leer bleiben.
func CleanDomain(s string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(s))
	if d == "" || d == DomainNone {
		return d, nil
	}
	if !isDomain(d) {
		d = protocol.DomainPrefix + d
	}
	if !domainRe.MatchString(d) {
		return "", fmt.Errorf("%w: %.60q (etwa finance, law, medicine, engineering, science oder none)", ErrUnknownDomain, s)
	}
	return d, nil
}

// domainRule: Wortstämme eines Gebiets, klein und mit ausgeschriebenen
// Umlauten (ae, oe, ue, ss). Ein Wort aus strong entscheidet allein, aus hint
// erst zusammen mit einem anderen.
type domainRule struct {
	name         string
	strong, hint *regexp.Regexp
}

func words(alternatives string) *regexp.Regexp {
	return regexp.MustCompile(`\b(?:` + alternatives + `)\b`)
}

var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "³", "3", "§", " paragraf ")

// creativeRe: Gedichte, Geschichten und Grüße nennen Fachwörter oft nur
// nebenbei oder im Bild und brauchen kein Fachmodell.
var creativeRe = words(`gedicht\w*|haiku\w*|limerick\w*|kurzgeschichte\w*|maerchen\w*|liedtext\w*|songtext\w*|liebesbrief\w*|(?:geburtstags|gruss|dankes|glueckwunsch)karte\w*|trinkspruch\w*|witze?|poems?|poetry|short story|bedtime story|fairy tale|lyrics|song|love letter|(?:birthday|greeting|thank[- ]you) (?:card|note)s?|toast|jokes?|puns?`)

// domainRules: das gemeinsame Grundvokabular aus spec/domains.md § 2.
var domainRules = []domainRule{
	{"finance", words(
		`mehrwertsteuer\w*|umsatzsteuer\w*|vorsteuer\w*|einkommens?teuer\w*|einkommenssteuer\w*|lohnsteuer\w*|gewerbesteuer\w*|koerperschafts?teuer\w*|grunderwerbs?teuer\w*|grundsteuer\w*|erbschafts?teuer\w*|schenkungs?teuer\w*|kapitalertrags?teuer\w*|abgeltungs?teuer\w*` +
			`|steuer(?:erklaerung|berat|klasse|satz|saetze|pflicht|frei|bescheid|recht|bilanz|freibetrag|last)\w*|finanzaemter|finanzamt\w*` +
			`|(?:finanz|lohn)?buchhalt\w*|buchfuehrung\w*|buchungss(?:atz|aetze)\w*|verbuch\w*|kontenrahmen\w*|skr ?0[34]|jahresabschl\w*|bilanzier\w*|abschreibungs?\w*|gewinn- und verlustrechnung|ustg|estg|ifrs|us-gaap|gaap|datev` +
			`|(?:kranken|haftpflicht|lebens|renten|sozial|hausrat|unfall|pflege|kfz)versicherung\w*|versicherungs(?:praemie|beitra|beitrae|summe|police|mathemat)\w*` +
			`|bookkeep\w*|value[- ]added tax|vat|income tax\w*|corporate tax\w*|capital gains?|tax (?:return|deduct|bracket|credit|liabilit)\w*|tax-deductible|withholding tax\w*|accounts (?:payable|receivable)|double[- ]entry|balance sheets?|income statements?|general ledger|accounting (?:standard|rule|entr)\w*|(?:annual|straight-line|asset|accumulated) depreciation|depreciate\w*|actuar\w*|insurance (?:premium|polic|claim)\w*|dividend\w*` +
			`|\w{4,}steuer|\w{4,}versicherung\w*|werbungskosten|hypothek\w*|mortgages?|tilgung\w*|zinsbindung|insolvenz\w*|bankruptcy|irs|w-[249]|401k|roth ira|etfs?|credit score|debt consolidation|umschuld\w*|cash ?flow statement`),
		words(`steuer|steuern|steuerlich\w*|absetz\w*|absetzbar\w*|rechnung\w*|bilanz\w*|zins(?:en|satz|saetze)|darlehen\w*|kredit\w*|hypothek\w*|aktien\w*|anleihen?|rendite\w*|versicher(?:n|t|ung|ungen|er)|spesen|betriebsausgaben?|selbststaendig\w*|freiberuf\w*` +
			`|tax|taxes|taxable|invoice\w*|deduct\w*|loans?|mortgages?|interest rates?|bonds?|insurance|insurer\w*|expenses?|accounting|accountants?|depreciation|amorti[sz]\w*|self-employed|freelanc\w*` +
			`|finanzierung\w*|eigenkapital|krankenkasse\w*|debts?|schulden|apr|deductibles?|premiums?|credit cards?|withholding|refinanc\w*|bank|altersvorsorge|rente`)},
	{"law", words(
		`strafgesetz\w*|grundgesetz\w*|stgb|bgb|stpo|zpo|dsgvo|gdpr|(?:miet|arbeits|straf|vertrags|familien|erb|urheber|verwaltungs|zivil|patent|marken|handels|gesellschafts|datenschutz|widerrufs|sorge|verkehrs)recht(?:s|lich\w*)?` +
			`|kuendigungs(?:schutz|frist)\w*|schadens?ersatz\w*|gewaehrleistungs?\w*|sittenwidrig\w*|verjaehr\w*|klageschrift\w*|einstweilige\w* verfuegung\w*|(?:amts|land|oberlandes|bundes|arbeits|verwaltungs|bundesverfassungs)gericht\w*|(?:miet|arbeits|kauf|ehe|werk)vertr\w*|rechtskraeftig\w*|rechtsgrundlage\w*` +
			`|plaintiff\w*|defendants?|statute of limitations|breach of contract|copyright (?:law|infringement)|(?:case|contract|criminal|employment|tenancy|labou?r|family|property|tort|constitutional|patent|copyright) law|tort|torts|habeas corpus|cease and desist|power of attorney|small claims` +
			`|sgb|agb|scheidung\w*|bussgeld\w*|fahrverbot\w*|abmahn\w*|inkasso\w*|nebenkostenabrechnung\w*|mietminderung\w*|aufhebungsvertrag\w*|security deposits?|civil code|dui|dmca|green card|child support|custody|patents?|patentier\w*|operating agreement|non-compete|arbitration|court order|wrongful termination|infringe\w*|rechtslage|rechtsschutz\w*`),
		words(`vertrag\w*|vertraege|kuendig\w*|klagen?|verklagen|gesetz|gesetze|gesetzlich\w*|rechtlich\w*|rechtens|vermieter\w*|mieter\w*|anwalt\w*|anwaelt\w*|rechtsanw\w*|urteil\w*|haftung\w*|haftbar\w*|haftet|abmahn\w*|testament\w*|kaution\w*|arbeitgeber\w*` +
			`|legal|legally|lawyers?|attorneys?|lawsuits?|landlords?|tenants?|evict\w*|contracts?|liable|liability|sued|court|statutory|jurisdictions?|employers?|lease` +
			`|paragraf|klauseln?|clauses?|unterhalt|divorce\w*|gewerkschaft\w*|krankgeschrieben|mahnschreiben|sue|visa|immigration|arrested|trademarks?|schuldner\w*|erbe|damages|unwirksam|zulaessig`)},
	{"medicine", words(
		`blutdruck\w*|bluthochdruck\w*|hypertension|hypertensive|diabet\w*|insulin\w*|antibioti[ck]\w*|ibuprofen|paracetamol|acetaminophen|amoxicillin|chemotherap\w*|herzinfarkt\w*|schlaganf\w*|heart attacks?|myocardial|tumou?r\w*|metastas\w*|krebs(?:erkrank|therap|patient)\w*|pneumoni\w*|lungenentzuendung\w*|blinddarm\w*|appendicitis|differential ?diagnos\w*|anamnes\w*|icd-1[01]|laborwert\w*|blutwert\w*|blutbild\w*|blood (?:pressure|tests?|thinners?|sugar)` +
			`|herzrhythmus\w*|arrhythmi\w*|vorhofflimmern|atrial fibrillation|asthma\w*|migraene\w*|migraines?|arthrose\w*|arthriti\w*|schilddruese\w*|thyroid\w*|cholesterin\w*|cholesterol|impf(?:ung|stoff|reaktion)\w*|vaccin\w*|wechselwirkung\w* (?:von|zwischen) medikament\w*|drug interactions?|beipackzettel\w*|hausarzt\w*|hausaerzt\w*` +
			`|differenzial ?diagnos\w*|\w*karzinom\w*|carcinoma\w*|onkolog\w*|oncolog\w*|lymphknoten\w*|lymph nodes?|[a-z]{4,}itis|morbus|\w*embolie\w*|embolism|copd|pathophysiolog\w*|phase i+ trial|mrsa|antidepressiv\w*|antidepressants?|ssris?|ekg|ecg|krankschreib\w*`),
		words(`symptom\w*|arzt|arztes|aerzt\w*|patienten|patientin\w*|patients|krankheit\w*|erkrank\w*|disease\w*|medikament\w*|medication\w*|therap\w*|schmerz\w*|fieber\w*|fever|diagnosis|diagnoses|diagnosen|behandlung\w*|nebenwirkung\w*|side effects?|dosis|dosierung\w*|dosage|doctors?|klinisch\w*|clinical\w*|allergi\w*|infekti?on\w*|entzuend\w*|inflammation|tabletten?|pain|nausea|uebelkeit|rash|ausschlag|roentgen\w*|mrt|mri` +
			`|\w+schmerzen|depression\w*|schwindel|krankenhaus\w*|hospital|diagnostiz\w*|diagnostik\w*|\w*insuffizienz|steroi\w*|serum|bp|gp|headaches?|icu|renal|kidneys?|nieren?|leber|liver|antibod\w*|antikoerper\w*|pharmac\w*|surgery|wirkstoff\w*|\d+ ?mg|mg/kg|geschwollen\w*|swollen|chronisch\w*|chronic`)},
	{"engineering", words(
		`festigkeitslehre|biegemoment\w*|bending moments?|flaechentraegheits\w*|stahlbeton\w*|reinforced concrete|drehmoment\w*|torque\w*|schubspannung\w*|shear (?:stress|force)\w*|zugfestigkeit\w*|tensile strength|yield strength|streckgrenze\w*|eurocode\w*|finite[- ]elemente?\w*|schweissn\w*|welds?|welding|zahnr(?:ad|aed)\w*|getriebe\w*|gearbox\w*|leiterquerschnitt\w*|leitungsquerschnitt\w*|fi-schalter\w*|vde(?: ?0100)?|schaltplan\w*|schaltplaene|kondensator\w*|capacitors?|resistors?|transistor\w*|mosfets?|operationsverstaerker\w*|op-?amps?|pcb|spannungsteiler\w*|voltage dividers?|kugellager\w*|ball bearings?|hydraulik\w*|hydraulic\w*|pneumati\w*|cnc\w*|load-bearing|tragwerk\w*|tragende\w*|waermedaemm\w*|wechselrichter\w*|drehstrom\w*|three-phase|vorwiderst\w*|statiker\w*` +
			`|din (?:en |iso |vde )*\d{3,}\w*|aci 318|per nec|nec 20\d\d|hvac|conduits?|ampacity|awg|rebar|joists?|waermetauscher\w*|heat exchangers?|druckverlust\w*|pressure drop|waermebedarf\w*|heizlast\w*|cooling load|chillers?|bewehrung\w*|estrich\w*|waermepumpe\w*|heat pumps?`),
		words(`circuit breakers?|widerstand\w*|spannung|voltage\w*|volt|ampere|amps?|strom|stromkreis\w*|circuits?|leitung\w*|motor|motoren|motors?|elektromotor\w*|beton\w*|concrete|balken|beams?|traeger|stahl\w*|steel|aluminium|belastung\w*|bearings?|schrauben?|bolts?|statik|durchmesser|diameter|wiring|watt|sicherung` +
			`|kn|kw|m3/h|\w*daemmung\w*|insulation|rohr\w*|pipes?|plumbing|drain|compressors?|kompressor\w*|breakers?|slab|lasten|pfosten|ventilator\w*|kessel\w*|boiler|druck|betriebsdruck|pump\w*|foundation|fundament\w*|volts|verdraht\w*|ducts?`)},
	{"science", words(
		`quantenmechani\w*|quantenphysik\w*|quantum (?:mechanics|physics|entanglement|tunnel\w*)|schroedinger\w*|relativitaetstheorie\w*|(?:general|special) relativity|thermodynami\w*|photosynthe\w*|fotosynthe\w*|mitochondri\w*|molekuel\w*|molecul\w*|atomkern\w*|enzym\w*|genom(?:e|s|ic|ik)?\w*|redox\w*|periodensystem\w*|periodic table|elektronenkonfiguration\w*|electron configuration\w*|lichtgeschwindigkeit\w*|speed of light|gravitations\w*|gravitational\w*|schwarze\w* loch\w*|schwarze\w* loecher\w*|black holes?|stoichiometr\w*|stoechiometr\w*|molare?\w* masse|molar mass\w*|isotop\w*|halbwertszeit\w*|radioa[ck]tiv\w*|evolutionstheorie|evolutionary biology|natural selection|zellteilung\w*|mitos\w*|meios\w*|chemische\w* (?:reaktion|bindung|gleichgewicht)\w*|chemical (?:bond|equilibrium)\w*|covalent\w*|plasmaphysik|plasma physics|kosmolog\w*|cosmolog\w*|astrophysi\w*|plate tectonics|plattentektonik` +
			`|tunneleffekt\w*|magnetfeld\w*|magnetic fields?|lorentz\w*|brownsche\w*|brownian|e\. ?coli|plasmid\w*|nmr|schwarzschild|einstein field|hydrogenation|hydrierung\w*|synapse\w*|mutation\w*|wellenfunktion\w*|wave ?function\w*|crispr|organic chem\w*|reaktionsgleichung\w*|aminosaeure\w*|amino acids?|photoelectric|doppler\w*`),
		words(`chemical reactions?|physik\w*|physikalisch\w*|physics|physicists?|chemie|chemisch\w*|chemistry|chemical\w*|biologi\w*|biology|biological\w*|dna|dns|rna|proteine?|proteins?|zellen|atome?|atoms?|elektronen|electrons?|protonen|protons?|photonen|photons?|entropie|entropy|saeure\w*|acids?|bakteri\w*|bacteri\w*|wellenlaenge\w*|wavelengths?|star|stars|sterne?|galax\w*|planeten?|planets?|catalysts?|katalysator\w*` +
			`|\w*saeuren?|\w*bakterien|synthesi[sz]e\w*|reaktion\w*|reactions?|teilchen|particles?|entangle\w*|verschraenk\w*|einstein\w*|kohlenstoff|kohlendioxid|carbon|methane?|oekosystem\w*|ecosystems?|mars|species|compounds?|temperatur\w*|solvents?|loesungsmittel\w*|evolution\w*`)},
}

// domainPart: So viele Bytes vom Anfang und vom Ende einer langen Nachricht
// zählen; sonst dauerte das Erkennen bei 100 KB fast eine halbe Sekunde.
const domainPart = 8000

// RouteDomain erkennt das Fachgebiet der letzten Nutzernachricht; leer, wenn
// keines klar vorn liegt. Im Zweifel keines: Ein falsches Gebiet holt ein
// ungeeignetes Modell. Trefferquote: TestDomainExamples.
func RouteDomain(msgs []protocol.ChatMessage) string {
	raw := shorten(lastUser(msgs))
	// In Programmieraufträgen heißen auch Muster und Bauteile der Software so
	// („circuit breaker“, „load“, „pipe“): Mehrdeutige Wörter reichen dort nicht.
	return domainOf(raw, strings.HasPrefix(Route([]protocol.ChatMessage{{Role: "user", Content: raw}}), "code"))
}

// shorten: Anfang und Ende eines langen Textes; davor oder danach steht der
// Auftrag.
func shorten(s string) string {
	if len(s) <= 2*domainPart {
		return s
	}
	return s[:domainPart] + "\n" + s[len(s)-domainPart:]
}

// domainOf: Gebiet eines Textes; mit strong nur, wenn ein eindeutiges Fachwort
// vorkommt.
func domainOf(raw string, strong bool) string {
	text := umlauts.Replace(strings.ToLower(shorten(raw)))
	if creativeRe.MatchString(text) {
		return ""
	}
	best, name := 0, ""
	for _, d := range domainRules {
		n := 2 * stems(d.strong, text)
		if n > 0 || !strong {
			n += stems(d.hint, text)
		}
		switch {
		case n > best:
			best, name = n, d.name
		case n == best:
			name = "" // zwei Gebiete gleichauf
		}
	}
	if best < 2 || name == "" {
		return ""
	}
	return protocol.DomainPrefix + name
}

// stems zählt verschiedene Treffer; Beugungen eines Wortes (gleicher Anfang)
// zählen einmal.
func stems(re *regexp.Regexp, text string) int {
	seen := map[string]bool{}
	for _, m := range re.FindAllString(text, -1) {
		seen[m[:min(len(m), 5)]] = true
	}
	return len(seen)
}

// agents: bekannte Agenten, wie dieser Auftrag sie sieht. Ein Fachgebiet, das
// ein fremder Knoten nur behauptet, zählt nicht: Ohne Messwert verdrängte er
// sonst eigene und vertraute Modelle (spec/domains.md § 6).
func (r *run) agents() []Agent {
	all := r.o.Dir.Agents()
	out := make([]Agent, len(all))
	for i, a := range all {
		if !a.Local && !a.Trusted {
			a.Skills = slices.DeleteFunc(slices.Clone(a.Skills), func(s string) bool { return isDomain(s) && !r.measured(a, s) })
		}
		out[i] = a
	}
	return out
}

func isDomain(s string) bool { return s == "domain" || strings.HasPrefix(s, protocol.DomainPrefix) }

func (r *run) measured(a Agent, skill string) bool {
	if r.o.Measure == nil {
		return false
	}
	_, _, ok := r.o.Measure(a, skill)
	return ok
}

// offersDomain: Ein Agent, der für den Auftrag in Frage kommt, bietet d oder
// ein verwandtes Gebiet an.
func (r *run) offersDomain(d string) bool {
	return slices.ContainsFunc(r.agents(), func(a Agent) bool {
		return r.admits(a) && slices.ContainsFunc(a.Skills, func(s string) bool { return protocol.RelatedSkills(s, d) })
	})
}

// offersAnyDomain: Es gibt ein Fachmodell im Grundvokabular; nur dann fragt
// der Koordinator das Router-Modell auch nach dem Gebiet.
func (r *run) offersAnyDomain() bool {
	return slices.ContainsFunc(domainRules, func(d domainRule) bool { return r.offersDomain(protocol.DomainPrefix + d.name) })
}

// applyDomain gibt eine reine Fachfrage an das Fachgebiet, wenn es jemand
// anbietet; sonst läuft sie weiter wie ohne Erkennung.
func (r *run) applyDomain() {
	if r.req.Domain == DomainNone {
		r.req.Domain = ""
	}
	r.ans.Domain = r.req.Domain
	if r.req.Domain == "" || r.req.Skill != "general" || !r.offersDomain(r.req.Domain) {
		return
	}
	r.req.Skill, r.ans.Skill, r.ans.RoutedBy = r.req.Domain, r.req.Domain, r.domainBy
	r.note(r.tr("Fachgebiet: %s.", r.req.Domain) + "\n\n")
}
