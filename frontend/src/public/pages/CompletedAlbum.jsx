import { Link } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import DriveGallery from '../../components/DriveGallery.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import { fmtDate } from '../../lib/util.js';
import PageShell from '../PageShell.jsx';

export default function CompletedAlbum() {
  const page = usePage();
  const a = page.data && page.data.Album;
  const items = (page.data && page.data.Items) || [];
  useTitle(a ? `${a.Name} photos` : 'Photos');

  if (!page.data) return <PageShell><PageState page={page} /></PageShell>;

  return (
    <PageShell>
      <p className="back"><Link to="/gallery/completed">← Completed treks</Link></p>
      <header className="page-head">
        <h1>{a.Name}</h1>
        <p className="muted">{a.Region} · {fmtDate(a.Date)}{items.length > 0 && ` · ${items.length} photos and videos`}</p>
      </header>
      {items.length ? <DriveGallery items={items} /> : (
        <div className="gallery"><p className="muted">{page.data.Unavailable ? "We couldn't load these photos just now. Please try again in a few minutes." : 'Photos coming soon.'}</p></div>
      )}
    </PageShell>
  );
}
