// Formatting helpers that match the Go template functions.

export const inr = (n) => Number(n || 0).toLocaleString('en-IN');

// "2026-11-07" -> "Sat, 7 Nov 2026"
export function fmtDate(s) {
  if (!s) return '';
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s);
  if (!m) return s;
  const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
  const day = d.toLocaleDateString('en-GB', { weekday: 'short', timeZone: 'UTC' });
  const mon = d.toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' });
  return `${day}, ${d.getUTCDate()} ${mon} ${d.getUTCFullYear()}`;
}

// A stored UTC timestamp ("2026-11-26 09:30:00") in Indian time: "26 Nov 2026, 3:00 pm IST"
export function fmtDateTime(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?/.exec(s || '');
  if (!m) return s || '';
  const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +(m[6] || 0)));
  const date = d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Asia/Kolkata' });
  const time = d.toLocaleTimeString('en-IN', { hour: 'numeric', minute: '2-digit', hour12: true, timeZone: 'Asia/Kolkata' });
  return `${date}, ${time} IST`;
}

export const photoURL =(p) => '/photos/' + String(p).split('/').map(encodeURIComponent).join('/');

export const initial = (s) => ([...String(s || '').trim()][0] || '?').toUpperCase();
export const firstWord = (s) => String(s || '').trim().split(/\s+/)[0] || '';
export const slug = (s) => String(s || '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
export const rating = (f) => Number(f || 0).toFixed(1);
export const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

export function stars(n) {
  const k = Math.max(0, Math.min(5, Math.round(n)));
  return '★'.repeat(k) + '☆'.repeat(5 - k);
}

export const lines = (s) => String(s || '').split('\n').map((l) => l.trim()).filter(Boolean);
export const paras = (s) => String(s || '').replace(/\r\n/g, '\n').split('\n\n').map((p) => p.trim()).filter(Boolean);

// "Title\nbody" chunks separated by a blank line (itinerary, FAQs).
export function blocks(s) {
  return paras(s).map((chunk) => {
    const i = chunk.indexOf('\n');
    return i < 0 ? { Title: chunk, Body: '' } : { Title: chunk.slice(0, i).trim(), Body: chunk.slice(i + 1).trim() };
  });
}

// The time the itinerary says the group gets back to Bangalore ("2:00 – 3:00 PM"),
// from its last "Arrive in Bangalore" step; empty when there is none with a time.
export function returnTime(itinerary) {
  const arrive = /(arriv\w*|back|reach\w*)\s+(back\s+)?(in|to|at)?\s*bangalore/i;
  const b = blocks(itinerary).filter((x) => arrive.test(`${x.Title} ${x.Body}`) && /\d/.test(x.Title)).pop();
  return b ? b.Title.replace(/^day\s*\d+\s*[·:-]\s*/i, '') : '';
}

export const digitsOnly = (s) => String(s || '').replace(/\D/g, '');

// A wa.me link to a phone number (10-digit Indian numbers get +91) with text filled in.
export function whatsappTo(phone, text) {
  let d = digitsOnly(phone);
  if (d.length === 10) d = '91' + d;
  return `https://wa.me/${d}` + (text ? `?text=${encodeURIComponent(text).replace(/\+/g, '%20')}` : '');
}

export const telLink = (phone) => String(phone || '').replace(/\s+/g, '');

export const today = () => new Date().toISOString().slice(0, 10);

// "Majestic, Shanthala Silks | 11:00 PM" lines -> [{ Place, Time }]
export function parsePickups(text) {
  return lines(text)
    .map((line) => {
      const i = line.indexOf("|");
      return i < 0 ? { Place: line.trim(), Time: "" } : { Place: line.slice(0, i).trim(), Time: line.slice(i + 1).trim() };
    })
    .filter((p) => p.Place);
}

// A line ending in ":" starts a titled group in the packing list.
export function carryGroups(text) {
  const out = [];
  for (const line of lines(text)) {
    if (line.endsWith(":")) {
      out.push({ Title: line.slice(0, -1).trim(), Items: [] });
      continue;
    }
    if (!out.length) out.push({ Title: "", Items: [] });
    out[out.length - 1].Items.push(line);
  }
  return out;
}

// Does the text contain the word (ignoring case)?
export const mentions = (text, word) => String(text || "").toLowerCase().includes(String(word).toLowerCase());
