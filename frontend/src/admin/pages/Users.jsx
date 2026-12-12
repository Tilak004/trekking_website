import { useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import { fmtDateTime, whatsappTo } from '../../lib/util.js';

// Everyone who has an account: trekkers who signed up with an email, and
// guests who booked with just a name and phone (the site made them an account).
export default function Users() {
  const page = usePage();
  const navigate = useNavigate();
  const { search } = useLocation();
  useTitle('Customers');
  const d = page.data;
  const [q, setQ] = useState(null);
  if (!d) return <PageState page={page} />;
  const query = q === null ? d.Q || '' : q;

  const go = (tab, text) => {
    const p = new URLSearchParams();
    if (tab && tab !== 'all') p.set('show', tab);
    if (text && text.trim()) p.set('q', text.trim());
    navigate(`/admin/users${p.toString() ? `?${p}` : ''}`);
  };

  return (
    <>
      <h1>Customers</h1>
      <p className="muted">Everyone who has booked or made an account. <b>Signed up</b> means they made an account with their email.
        <b> Guest</b> means they booked with just a name and phone number, without signing up.</p>

      <form className="c-filters" onSubmit={(e) => { e.preventDefault(); go(d.Tab, query); }}>
        <label>Search
          <input type="search" value={query} onChange={(e) => setQ(e.target.value)} placeholder="Name, phone or email" />
        </label>
        <button className="btn small ghost">Search</button>
        {(d.Q || d.Tab !== 'all') && search.length > 1 && <Link className="small c-filters-reset" to="/admin/users" onClick={() => setQ('')}>Reset</Link>}
      </form>

      <nav className="tabs">
        {d.Tabs.map((t) => (
          <Link key={t.Key} to={`/admin/users?${new URLSearchParams({ ...(t.Key !== 'all' && { show: t.Key }), ...(d.Q && { q: d.Q }) })}`}
            className={t.Key === d.Tab ? 'on' : undefined}>
            {t.Label} <span className={t.Key === 'duplicates' && t.Count ? 'status pending' : 'muted small'}>{t.Count}</span>
          </Link>
        ))}
      </nav>

      {d.Tab === 'duplicates' && (
        <p className="muted small">These accounts share a phone number, usually because someone booked as a guest and later signed up with their email.
          Their bookings are kept under each account separately. Nothing here is merged automatically.</p>
      )}
      {d.Tab === 'repeat' && <p className="muted small">Trekkers with two or more approved or completed bookings.</p>}

      <div className="table-wrap">
        <table className="table">
          <tbody>
            <tr><th>Name</th><th>Phone</th><th>Email</th><th>Bookings</th><th>Joined</th><th>Account</th></tr>
            {d.Users && d.Users.length ? d.Users.map((u) => (
              <tr key={u.ID}>
                <td>
                  <strong>{u.Name}</strong>
                  {u.Duplicate && u.Duplicate.length > 0 && (
                    <><br /><span className="status pending" title="Another account has the same phone number">Possible duplicate</span>
                      <span className="muted small"> same phone as {u.Duplicate.join(', ')}</span></>
                  )}
                </td>
                <td>{u.Phone ? <><a href={`tel:${u.Phone}`}>{u.Phone}</a><br /><a className="small" href={whatsappTo(u.Phone, '')} target="_blank" rel="noopener noreferrer">WhatsApp</a></> : <span className="muted">–</span>}</td>
                <td>{u.Email ? <a href={`mailto:${u.Email}`}>{u.Email}</a> : <span className="muted">–</span>}</td>
                <td>
                  {u.Bookings
                    ? <Link to={`/admin/registrations?user=${u.ID}&status=all&scope=all`} title="See this person's bookings">{u.Bookings}</Link>
                    : <span className="muted">0</span>}
                  {u.Confirmed ? <span className="muted small"> · {u.Confirmed} confirmed</span> : null}
                </td>
                <td className="small">{fmtDateTime(u.CreatedAt)}</td>
                <td>{u.Guest ? <span className="status">Guest</span> : <span className="status approved">Signed up</span>}</td>
              </tr>
            )) : <tr><td colSpan={6} className="muted">No customers match.</td></tr>}
          </tbody>
        </table>
      </div>
    </>
  );
}
