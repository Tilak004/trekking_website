import { Link } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import { fmtDate } from '../../lib/util.js';
import PageShell from '../PageShell.jsx';
import { GalleryTabs } from './Gallery.jsx';

const count = (n, word) => `${n} ${word}${n === 1 ? '' : 's'}`;

export default function CompletedTreks() {
  const page = usePage();
  const list = (page.data && page.data.Completed) || [];
  useTitle('Completed treks');

  if (!page.data) return <PageShell><PageState page={page} /></PageShell>;

  return (
    <PageShell>
      <header className="page-head">
        <h1>Completed treks</h1>
        <p className="muted">Treks we have already done. Open one to see every photo and video from the day.</p>
      </header>
      <GalleryTabs active="completed" />
      {list.length ? (
        <div className="grid">
          {list.map((c) => (
            <Link className="card trek-card" to={`/gallery/completed/${c.ID}`} key={c.ID}>
              <div className="card-img" style={c.Cover ? { backgroundImage: `url('${c.Cover}')` } : undefined}>
              </div>
              <div className="card-body">
                <p className="eyebrow">{c.Region}</p>
                <h3>{c.Name}</h3>
                <div className="card-bottom">
                  <span>{fmtDate(c.Date)}</span>
                  <span className="muted">{[c.Photos > 0 && count(c.Photos, 'photo'), c.Videos > 0 && count(c.Videos, 'video')].filter(Boolean).join(' · ')}</span>
                </div>
              </div>
            </Link>
          ))}
        </div>
      ) : (
        <div className="gallery"><p className="muted">Photos from our completed treks are coming soon.</p></div>
      )}
    </PageShell>
  );
}
