// Vis says who can see a form field: everyone on the website, only trekkers
// who have paid, or only the team here in admin.
export default function Vis({ to }) {
  if (to === 'public') return <span className="vis public" title="Shown on the website">Public</span>;
  if (to === 'paid') return <span className="vis paid" title="Only sent to trekkers who have paid">After payment</span>;
  return <span className="vis admin" title="Only used here in admin, never shown to trekkers">Admin only</span>;
}
