import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const DIR = path.dirname(fileURLToPath(import.meta.url));

function extract(file) {
  const full = path.join(DIR, file);
  const j = JSON.parse(fs.readFileSync(full, 'utf8'));
  const a = j.audits;
  const reqs = a['network-requests']?.details?.items || [];
  const jsReqs = reqs.filter(r => r.resourceType === 'Script');
  const cssReqs = reqs.filter(r => r.resourceType === 'Stylesheet');
  const imgReqs = reqs.filter(r => r.resourceType === 'Image');
  const fontReqs = reqs.filter(r => r.resourceType === 'Font');
  const domains = new Set(reqs.map(r => { try { return new URL(r.url).hostname; } catch { return ''; } }).filter(Boolean));

  const failingAudits = (catKey) =>
    (j.categories[catKey]?.auditRefs || [])
      .filter(ref => ref.weight > 0)
      .map(ref => a[ref.id])
      .filter(x => x && x.score !== null && x.score < 1)
      .map(x => ({ id: x.id, title: x.title, score: x.score, displayValue: x.displayValue || '' }));

  return {
    file,
    requestedUrl: j.requestedUrl,
    mainDocumentUrl: j.mainDocumentUrl,
    urlMatch: j.requestedUrl === j.mainDocumentUrl,
    scores: {
      performance: Math.round((j.categories.performance?.score || 0) * 100),
      accessibility: Math.round((j.categories.accessibility?.score || 0) * 100),
      bestPractices: Math.round((j.categories['best-practices']?.score || 0) * 100),
      seo: Math.round((j.categories.seo?.score || 0) * 100),
    },
    vitals: {
      ttfbMs: Math.round(a['server-response-time']?.numericValue || 0),
      fcpMs: Math.round(a['first-contentful-paint']?.numericValue || 0),
      lcpMs: Math.round(a['largest-contentful-paint']?.numericValue || 0),
      tbtMs: Math.round(a['total-blocking-time']?.numericValue || 0),
      cls: +(a['cumulative-layout-shift']?.numericValue || 0).toFixed(3),
      speedIndexMs: Math.round(a['speed-index']?.numericValue || 0),
      ttiMs: Math.round(a['interactive']?.numericValue || 0),
    },
    payload: {
      totalTransferKB: Math.round((a['total-byte-weight']?.numericValue || 0) / 1024),
      totalRequests: reqs.length,
      domains: domains.size,
      jsCount: jsReqs.length,
      jsTransferKB: Math.round(jsReqs.reduce((s, r) => s + (r.transferSize || 0), 0) / 1024),
      jsDecodedKB: Math.round(jsReqs.reduce((s, r) => s + (r.resourceSize || 0), 0) / 1024),
      cssCount: cssReqs.length,
      cssDecodedKB: Math.round(cssReqs.reduce((s, r) => s + (r.resourceSize || 0), 0) / 1024),
      fontCount: fontReqs.length,
      fontTransferKB: Math.round(fontReqs.reduce((s, r) => s + (r.transferSize || 0), 0) / 1024),
      imgCount: imgReqs.length,
      imgTransferKB: Math.round(imgReqs.reduce((s, r) => s + (r.transferSize || 0), 0) / 1024),
    },
    failing: {
      accessibility: failingAudits('accessibility'),
      bestPractices: failingAudits('best-practices'),
      seo: failingAudits('seo'),
      performance: failingAudits('performance'),
    }
  };
}

const files = [
  'live-home-desktop.json',
  'live-home-mobile.json',
  'live-epg-desktop.json',
  'live-epg-mobile.json',
  'local-home-desktop.json',
  'local-home-mobile.json',
  'local-epg-desktop.json',
  'local-epg-mobile.json',
];

const summary = {
  generatedAt: new Date().toISOString(),
  runs: Object.fromEntries(files.map(f => [f.replace('.json', ''), extract(f)])),
};

fs.writeFileSync(path.join(DIR, 'comparison-summary.json'), JSON.stringify(summary, null, 2));

for (const [k, v] of Object.entries(summary.runs)) {
  console.log(`\n${k}: scores=${JSON.stringify(v.scores)} | FCP=${v.vitals.fcpMs}ms LCP=${v.vitals.lcpMs}ms TBT=${v.vitals.tbtMs}ms CLS=${v.vitals.cls} | Reqs=${v.payload.totalRequests} Domains=${v.payload.domains} JS=${v.payload.jsCount}(${v.payload.jsDecodedKB}KB dec) Total=${v.payload.totalTransferKB}KB`);
  if (v.failing.accessibility.length) console.log('  a11y fails:', v.failing.accessibility.map(x => x.id));
  if (v.failing.bestPractices.length) console.log('  bp fails:', v.failing.bestPractices.map(x => x.id));
  if (v.failing.seo.length) console.log('  seo fails:', v.failing.seo.map(x => x.id));
}
