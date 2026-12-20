import { Link, useLocation, useNavigate } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import { useSession } from '../../lib/session.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import { fmtDate, inr } from '../../lib/util.js';
import RegTable from '../RegTable.jsx';

export default function Registrations() {
  const page = usePage();
  const navigate = useNavigate();
  const { search } = useLocation();
  const { PublicURL } = useSession();
  useTitle('Registrations');
  const d = page.data;
  if (!d) return <PageState page={page} />;

  // A filter changed: keep the others, drop the changed one's old value.
  // Changing the trek also clears the date, since dates belong to a trek.
  const setFilter = (key, value) => {
    const q = new URLSearchParams(search);
    if (value && value !== '0' && !(key === 'status' && value === 'active')) q.set(key, value);
    else q.delete(key);
    if (key === 'trek') q.delete('event');
    navigate(`/admin/registrations${q.toString() ? `?${q}` : ''}`);
  };
  const filtered = search.length > 1;
  const trek = (d.Treks || []).find((t) => t.ID === d.Trek);
  const status = (d.Statuses || []).find((s) => s.Key === d.Status);

  return (
    <>
      <div className="c-head">
        <h1>Registrations</h1>
        <a className="btn ghost" href={`/admin/registrations.csv?${d.Query}`} title="Downloads exactly the registrations shown below">Download CSV</a>
      </div>

      <div className="c-filters panel">
        <label>Trek
          <select value={d.Trek || 0} onChange={(e) => setFilter('trek', e.target.value)}>
            <option value="0">All treks</option>
            {(d.Treks || []).map((t) => <option key={t.ID} value={t.ID}>{t.Name}{!t.Active ? ' (hidden)' : ''}</option>)}
          </select>
        </label>
        <label>Date
          <select value={d.Event || 0} onChange={(e) => setFilter('event', e.target.value)}>
            <option value="0">{d.Trek ? 'All dates of this trek' : d.Scope === 'all' ? 'All dates' : 'All upcoming dates'}</option>
            {(d.Events || []).map((e) => (
              <option key={e.ID} value={e.ID}>
                {d.Trek ? '' : `${e.TrekName} · `}{fmtDate(e.StartDate)}{e.Past ? ' (past)' : ''}{e.IsCancelled ? ' (cancelled)' : ''} · {e.Active} active
              </option>
            ))}
          </select>
        </label>
        <label>Status
          <select value={d.Status} onChange={(e) => setFilter('status', e.target.value)}>
            {d.Status === 'approved' && <option value="approved">Approved</option>}
            {d.Statuses.map((s) => <option key={s.Key} value={s.Key}>{s.Label}</option>)}
          </select>
        </label>
        {!d.Trek && !d.Event && (
          <label>Show
            <select value={d.Scope} onChange={(e) => setFilter('scope', e.target.value)}>
              <option value="current">Upcoming dates only</option>
              <option value="all">Including past dates</option>
            </select>
          </label>
        )}
        {filtered && <Link className="small c-filters-reset" to="/admin/registrations">Reset filters</Link>}
      </div>

      {d.CustomerID ? (
        <p className="flash">Showing only the bookings of <b>{d.UserName || `customer #${d.CustomerID}`}</b>.{' '}
          <Link to="/admin/registrations">Show everyone</Link> · <Link to="/admin/users">Back to customers</Link></p>
      ) : null}
      <p className="c-summary">
        Showing <b>{d.Registrations} {d.Registrations === 1 ? 'registration' : 'registrations'}</b> ({d.People} {d.People === 1 ? 'person' : 'people'})
        {' · '}{trek ? trek.Name : 'all treks'}
        {' · '}{status ? status.Label.toLowerCase() : d.Status}
        {d.Status === 'closed' || d.Status === 'all' ? null : <span className="muted"> · cancelled and rejected are hidden (pick “Cancelled or rejected” or “Everything” under Status to see them)</span>}
        {(d.Status === 'all') && d.ActivePeople !== d.People ? <span className="muted"> · {d.ActivePeople} of these people still count</span> : null}
      </p>

      {d.Groups && d.Groups.length ? d.Groups.map((g) => (
        <section className="bk-trek c-block" key={g.Slug}>
          <h2 className="bk-trek-head">
            <a href={`${PublicURL}/treks/${g.Slug}`} target="_blank" rel="noopener noreferrer">{g.Name}</a>{' '}
            <span className="muted small">{g.Count} {g.Count === 1 ? 'registration' : 'registrations'}</span>
          </h2>
          {g.Dates.map((dt) => (
            <div className="bk-date-group" key={dt.Batch.ID}>
              <div className="bk-date-head">
                <strong>{fmtDate(dt.Batch.StartDate)}</strong>
                <span className="muted small">
                  {dt.Batch.Taken} / {dt.Batch.Seats} seats confirmed · Lead: {dt.Batch.LeadName || 'not assigned'}
                  {dt.Due ? <> · <b>₹{inr(dt.Due)} still to collect</b></> : null}
                </span>
                <Link className="small" to={`/admin/events/${dt.Batch.ID}`}>Open event →</Link>
              </div>
              <RegTable bookings={dt.Bookings} back={d.Back} />
            </div>
          ))}
        </section>
      )) : <p className="muted">No registrations match these filters.</p>}
    </>
  );
}
