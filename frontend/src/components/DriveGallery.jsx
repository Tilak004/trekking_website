import { useEffect, useState } from 'react';

// A grid of photos and videos that live in Google Drive. Photos open full size,
// videos play in Google's own player, and the arrow keys move between them.
export default function DriveGallery({ items }) {
  const [open, setOpen] = useState(null); // index of the item shown full size
  const n = items.length;

  useEffect(() => {
    if (open === null) return undefined;
    const onKey = (e) => {
      if (e.key === 'Escape') setOpen(null);
      if (e.key === 'ArrowLeft') setOpen((i) => (i - 1 + n) % n);
      if (e.key === 'ArrowRight') setOpen((i) => (i + 1) % n);
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open, n]);

  const go = (i) => setOpen((i + n) % n);
  const cur = open === null ? null : items[open];

  return (
    <>
      <div className="gallery drive-grid">
        {items.map((it, i) => (
          <a href={it.Video ? it.Embed : it.Full} key={it.ID} onClick={(e) => { e.preventDefault(); setOpen(i); }}
            aria-label={it.Video ? 'Play video' : 'Open photo'}>
            <img src={it.Thumb} alt="Trek photo" loading="lazy" referrerPolicy="no-referrer" />
            {it.Video && <span className="play-badge" aria-hidden="true">▶</span>}
          </a>
        ))}
      </div>

      {cur && (
        <div className="lightbox" onClick={(e) => { if (e.target === e.currentTarget) setOpen(null); }}>
          <button className="lb-close" aria-label="Close" onClick={() => setOpen(null)}>×</button>
          {n > 1 && <button className="lb-prev" aria-label="Previous" onClick={() => go(open - 1)}>‹</button>}
          {cur.Video
            ? <iframe key={cur.ID} className="lb-video" src={cur.Embed} title="Trek video" allow="autoplay; fullscreen" allowFullScreen />
            : <img key={cur.ID} src={cur.Full} alt="Trek photo" referrerPolicy="no-referrer" />}
          {n > 1 && <button className="lb-next" aria-label="Next" onClick={() => go(open + 1)}>›</button>}
        </div>
      )}
    </>
  );
}
