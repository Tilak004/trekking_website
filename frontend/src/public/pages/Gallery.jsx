import { Link } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import PhotoGrid from '../../components/PhotoGrid.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import PageShell from '../PageShell.jsx';

// The two tabs at the top of the Gallery pages.
export function GalleryTabs({ active }) {
  return (
    <nav className="tabs" aria-label="Gallery sections">
      <Link to="/gallery" className={active === 'photos' ? 'on' : ''}>Photos</Link>
      <Link to="/gallery/completed" className={active === 'completed' ? 'on' : ''}>Completed treks</Link>
    </nav>
  );
}

export default function Gallery() {
  const page = usePage();
  const photos = (page.data && page.data.Gallery) || [];
  useTitle('Gallery');

  if (!page.data) return <PageShell><PageState page={page} /></PageShell>;

  return (
    <PageShell>
      <header className="page-head">
        <h1>Gallery</h1>
        <p className="muted">Snapshots from our treks. Tap any photo to see it full size.</p>
      </header>
      <GalleryTabs active="photos" />
      {photos.length ? <PhotoGrid photos={photos} /> : <div className="gallery"><p className="muted">Photos coming soon.</p></div>}
    </PageShell>
  );
}
