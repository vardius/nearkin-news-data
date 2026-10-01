// Country names in the languages the news comes in, from the locale data every JavaScript engine
// carries (CLDR): node scripts/country-names.mjs countryInfo.txt > country-names.json. The
// gazetteer builder (aggregator/cmd/gazetteer) reads the output.
import { readFileSync } from 'node:fs';

const LANGS = ['en', 'uk', 'pl', 'ru', 'de', 'fr', 'es', 'pt', 'ro', 'tr', 'ar', 'he', 'fa'];
const codes = readFileSync(process.argv[2], 'utf8')
  .split('\n')
  .filter((line) => line && !line.startsWith('#'))
  .map((line) => line.split('\t')[0])
  .filter((code) => /^[A-Z]{2}$/.test(code));

const out = {};
for (const code of codes) {
  const names = new Set();
  for (const lang of LANGS) {
    const name = new Intl.DisplayNames([lang], { type: 'region' }).of(code);
    if (name && name !== code) names.add(name);
  }
  out[code] = [...names];
}
process.stdout.write(JSON.stringify(out));
