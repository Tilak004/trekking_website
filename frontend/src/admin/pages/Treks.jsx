import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import { PhotoPicker, TrekPhotos } from '../PhotoPicker.jsx';
import Vis from '../Vis.jsx';
import { useSession } from '../../lib/session.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import { useSubmit } from '../../lib/useSubmit.js';
import { fmtDate, inr, rating } from '../../lib/util.js';

export function Treks() {
  const page = usePage();
  useTitle('Treks');
  const d = page.data;
  if (!d) return <PageState page={page} />;
  const pending = (d.Pending || []).length;
  return (
    <>
      <div className="head-row">
        <h1>Treks</h1>
        <span className="head-actions"><Link className="btn ghost" to="/admin/trek-defaults">Trek defaults</Link> <Link className="btn" to="/admin/treks/new">+ New trek</Link></span>
      </div>
      <p className="muted">A <b>trek</b> is the place: its name, price, itinerary, photos and pickup points, which make up its page on the website.
        The days it runs are <b>events</b> (one event = this trek on one date, with its own seats, lead and registrations).
        Add and manage dates under <Link to="/admin/events">Events</Link>.</p>
      {pending > 0 && (
        <p className="flash"><Link to="/admin/events?show=pending"><b>{pending}</b> {pending === 1 ? 'date' : 'dates'} proposed by trek leads, waiting for your approval →</Link></p>
      )}
      <div className="table-wrap">
        <table className="table">
          <tbody>
            <tr><th>Trek</th><th>Difficulty</th><th>Price</th><th>Next date</th><th>Rating</th><th>On website</th><th /></tr>
            {d.Treks && d.Treks.length ? d.Treks.map((t) => (
              <tr key={t.ID}>
                <td><strong>{t.Name}</strong><br /><span className="muted small">{t.Region}</span></td>
                <td>{t.Difficulty}</td>
                <td>₹{inr(t.Price)}</td>
                <td>{t.NextBatch ? fmtDate(t.NextBatch) : <span className="muted">none</span>}</td>
                <td>{t.Ratings ? `${rating(t.AvgRating)} (${t.Ratings})` : '–'}</td>
                <td>{t.Active ? 'Visible' : <span className="muted">Hidden</span>}</td>
                <td className="actions">
                  <Link className="btn small ghost" to={`/admin/treks/${t.ID}`}>Edit trek</Link>
                  <Link className="btn small ghost" to={`/admin/events?trek=${t.ID}`}>Dates</Link>
                  <Link className="btn small ghost" to={`/admin/registrations?trek=${t.ID}`}>Registrations</Link>
                </td>
              </tr>
            )) : <tr><td colSpan={7} className="muted">No treks yet.</td></tr>}
          </tbody>
        </table>
      </div>
    </>
  );
}

function Section({ title, children }) {
  return <div className="form-section"><h3>{title}</h3>{children && <p className="muted small">{children}</p>}</div>;
}

// UseDefault copies the common text from Trek defaults into one field of the
// trek form. It asks before replacing text that is already there.
function UseDefault({ field, defaults }) {
  const text = defaults && defaults[field];
  if (!text) return null;
  const fill = (e) => {
    const box = e.currentTarget.closest('label').querySelector('textarea');
    if (box.value.trim() && box.value.trim() !== text.trim() && !window.confirm('Replace what is in this box with the trek defaults?')) return;
    box.value = text;
  };
  return <button type="button" className="linklike small use-default" onClick={fill}>Use trek defaults</button>;
}

export function TrekDefaults() {
  const page = usePage();
  const { submit, busy, error } = useSubmit();
  useTitle('Trek defaults');
  const d = page.data;
  if (!d) return <PageState page={page} />;
  const v = d.Defaults || {};
  return (
    <>
      <p className="crumb"><Link to="/admin/treks">← All treks</Link></p>
      <h1>Trek defaults</h1>
      <p className="muted">Text that's the same for most treks. New treks start with it filled in, and on any trek you can press
        "Use trek defaults" to pull it in. Each trek keeps its own copy, so you can still change it per trek.</p>
      {error && <div className="flash err">{error}</div>}
      <form onSubmit={submit('/admin/trek-defaults')} className="form panel">
        <label>Not included (one per line) <textarea name="exclusions" rows="6" defaultValue={v.exclusions} /></label>
        <label>What to carry (one per line) <textarea name="things_to_carry" rows="10" defaultValue={v.things_to_carry} />
          <span className="hint">Optional groups: a line ending in a colon, like <code>Clothing:</code>, starts a group.</span></label>
        <label>FAQs <textarea name="faqs" rows="12" defaultValue={v.faqs} />
          <span className="hint">First line is the question, the next lines are the answer. Leave a blank line between questions.</span></label>
        <label>WhatsApp channel link <input name="whatsapp_channel" defaultValue={d.Channel || ''} placeholder="https://whatsapp.com/channel/…" />
          <span className="hint">Sent to trekkers after their trek, so they can follow future announcements.</span></label>
        <button className="btn" disabled={busy}>Save defaults</button>
      </form>
    </>
  );
}

export function TrekForm() {
  const { id } = useParams();
  const page = usePage();
  const { PublicURL } = useSession();
  const { submit, busy, error } = useSubmit();
  const trailForm = useSubmit();
  const [tpl, setTpl] = useState('');
  const d = page.data;
  useTitle(d && (d.Trek.ID ? `Edit ${d.Trek.Name}` : 'New trek'));
  if (page.notFound) return <p className="muted">Trek not found. <Link to="/admin/treks">Back to treks</Link></p>;
  if (!d) return <PageState page={page} />;
  const isNew = !d.Trek.ID;
  // A new trek can start from a known trek: its fixed facts fill the form.
  const known = isNew && tpl ? (d.Library || []).find((k) => k.Slug === tpl) : null;
  const t = known ? { ...d.Trek, ...known } : d.Trek;

  return (
    <>
      <p className="crumb">
        <Link to="/admin/treks">← All treks</Link>
        {!isNew && <> · <a href={`${PublicURL}/treks/${t.Slug}`} target="_blank" rel="noopener noreferrer">View public page</a></>}
      </p>
      <h1>{isNew ? 'New trek' : `Edit ${t.Name}`}</h1>
      <p className="muted vis-legend">
        <span>Each field says who sees it:</span>
        <span><Vis to="public" /> on the website</span>
        <span><Vis to="paid" /> only trekkers who paid</span>
        <span><Vis to="admin" /> only the team, here</span>
      </p>

      {!isNew && (
        <form key={`trail-${t.ID}-${t.TrailUpdated}`} onSubmit={trailForm.submit(`/admin/treks/${t.ID}/trail`)} className="form panel trail-form">
          <strong>Trail status</strong> <Vis to="public" /> <span className="muted small">Shown on the trek page and cards. Saves on its own.{t.TrailUpdated ? ` Last updated ${fmtDate(t.TrailUpdated)}.` : ''}</span>
          {trailForm.error && <div className="flash err">{trailForm.error}</div>}
          <div className="row">
            <label>Status
              <select name="trail_status" defaultValue={t.TrailStatus || ''}>
                <option value="">Not shown</option>
                <option value="open">Open</option>
                <option value="closed">Closed</option>
              </select>
            </label>
            <label>Note (optional) <input name="trail_note" defaultValue={t.TrailNote} maxLength={160} placeholder="e.g. Closed by forest department till 15 Nov" /></label>
          </div>
          <button className="btn small" disabled={trailForm.busy}>Update status</button>
        </form>
      )}

      {isNew && (d.Library || []).length > 0 && (
        <div className="panel start-from">
          <label>Start from a known trek <Vis to="admin" />
            <select value={tpl} onChange={(e) => setTpl(e.target.value)}>
              <option value="">Blank trek</option>
              {d.Library.map((k) => <option key={k.Slug} value={k.Slug}>{k.Name}</option>)}
            </select>
            <span className="hint">Fills in the trek's fixed details (region, distance, summary, description, itinerary, inclusions and more). Then add the price, cover photo and pickup times, and check everything before saving.</span>
          </label>
        </div>
      )}
      <form key={t.ID || `new-${tpl}`} onSubmit={submit(isNew ? '/admin/treks/new' : `/admin/treks/${id}`)} className="form panel">
        {(error || d.Err) && <div className="flash err">{error || d.Err}</div>}

        <Section title="Basics">Shown at the top of the trek page and on trek cards.</Section>
        <div className="row">
          <label>Name <Vis to="public" /> <input name="name" defaultValue={t.Name} required maxLength={120} /></label>
          <label>URL slug <Vis to="public" /> <input name="slug" defaultValue={t.Slug} placeholder="auto from name" maxLength={120} />
            <span className="hint">The last part of the page address: beyondexpeditions.in/treks/<b>{t.Slug || 'slug'}</b>. Changing it breaks links already shared.</span></label>
        </div>
        <div className="row">
          <label>Region <Vis to="public" /> <input name="region" defaultValue={t.Region} placeholder="e.g. Chikkamagaluru" /></label>
          <label>Duration <Vis to="public" /> <input name="duration" defaultValue={t.Duration} placeholder="e.g. 2 days / 1 night" /></label>
        </div>
        <div className="row">
          <label>Distance (km) <Vis to="public" /> <input type="number" name="distance_km" defaultValue={t.DistanceKm} min="0" /></label>
          <label>Max altitude (m) <Vis to="public" /> <input type="number" name="max_altitude" defaultValue={t.MaxAltitude} min="0" /></label>
          <label>Difficulty <Vis to="public" />
            <select name="difficulty" defaultValue={t.Difficulty}>
              {d.Difficulties.map((x) => <option key={x}>{x}</option>)}
            </select>
          </label>
          <label>Price per person (₹) <Vis to="public" /> <input type="number" name="price" defaultValue={t.Price} min="0" required />
            <span className="hint">What trekkers pay.</span></label>
          <label>Original price (₹, optional) <Vis to="public" /> <input type="number" name="original_price" defaultValue={t.OriginalPrice || ''} min="0" placeholder="e.g. 1499" />
            <span className="hint">Shown struck through before the price, like <s>₹1,499</s> ₹1,099. Leave empty for no discount.</span></label>
        </div>
        <label>Short summary <Vis to="public" /> <input name="summary" defaultValue={t.Summary} maxLength={300} /><span className="hint">One or two lines on the trek cards and under the trek name.</span></label>
        <label>Full description <Vis to="public" /> <textarea name="description" rows="8" defaultValue={t.Description} /></label>
        <label>Best season <Vis to="public" /> <input name="best_season" defaultValue={t.BestSeason} placeholder="e.g. September – February" maxLength={80} /></label>

        <Section title="Trip details">The itinerary, what's included and what to bring, on the trek page.</Section>
        <label>Itinerary <Vis to="public" />
          <textarea name="itinerary" rows="10" defaultValue={t.Itinerary} />
          <span className="hint">One step per paragraph. The first line is the time or day, the next lines are the details. Leave a blank line between steps.</span>
        </label>
        <div className="row">
          <label>Included (one per line) <Vis to="public" /> <textarea name="inclusions" rows="6" defaultValue={t.Inclusions} /></label>
          <label>Not included (one per line) <Vis to="public" /> <textarea name="exclusions" rows="6" defaultValue={t.Exclusions} /><UseDefault field="exclusions" defaults={d.Defaults} /></label>
        </div>
        <label>What to carry (one per line) <Vis to="public" /> <textarea name="things_to_carry" rows="8" defaultValue={t.ThingsToCarry} placeholder={'Clothing:\nFull-sleeve T-shirt\nRain jacket\nFootwear:\nTrekking shoes with good grip'} />
          <span className="hint">Optional groups: a line ending in a colon, like <code>Clothing:</code>, starts a group.</span><UseDefault field="things_to_carry" defaults={d.Defaults} /></label>
        <label>FAQs <Vis to="public" />
          <textarea name="faqs" rows="8" defaultValue={t.FAQs} />
          <span className="hint">First line is the question, the next lines are the answer. Leave a blank line between questions.</span>
          <UseDefault field="faqs" defaults={d.Defaults} />
        </label>

        <Section title="Photos" />
        <div className="field">
          <strong>Cover photo</strong> <Vis to="public" />
          <PhotoPicker name="photo" value={t.Photo} options={d.Photos} emptyLabel="— none (uses a mountain graphic) —" />
        </div>
        <div className="field">
          <strong>Trek photos</strong> <Vis to="public" />
          {isNew
            ? <span className="hint">Save the trek first, then come back here to add its photos (they appear in the Photos section of the trek page).</span>
            : <><span className="hint">The photos shown in the Photos section of the trek page. They upload straight away; you don't need to press Save.</span>
              <TrekPhotos key={t.Slug} slug={t.Slug} photos={d.TrekPhotos} /></>}
        </div>

        <Section title="Map, chart and trek finder" />
        <div className="row">
          <label>Latitude <Vis to="public" /> <input name="lat" defaultValue={t.Lat || ''} placeholder="e.g. 13.13" inputMode="decimal" />
            <span className="hint">With longitude, puts a pin for this trek on the home page map.</span></label>
          <label>Longitude <Vis to="public" /> <input name="lng" defaultValue={t.Lng || ''} placeholder="e.g. 75.27" inputMode="decimal" /></label>
          <label>Finder tags <Vis to="admin" /> <input name="tags" defaultValue={t.Tags} placeholder="waterfalls, grasslands, sunrise, forest, summit, rocky" />
            <span className="hint">Never displayed. The trek finder quiz uses them to match trekkers to this trek. Comma separated.</span></label>
        </div>
        <label>Elevation profile (optional) <Vis to="public" />
          <textarea name="elevation" rows="4" defaultValue={t.Elevation} placeholder={'0 820\n2.5 1100\n5 1520'} />
          <span className="hint">Draws the height chart on the trek page. One point per line: distance in km, then altitude in m. Take these from a GPS track (Strava, Wikiloc). Leave empty to hide the chart.</span>
        </label>

        <Section title="Booking" />
        <label>Pickup points (one per line) <Vis to="public" /> <textarea name="pickup_points" rows="4" defaultValue={t.PickupPoints} placeholder={'Majestic, Shanthala Silks | 11:00 PM\nIndiranagar Metro | 11:30 PM\nSilk Board Junction | 1:00 AM'} />
          <span className="hint">Add the time after a <code>|</code>. Trekkers see the times on the trek page and pick one when booking.</span></label>
        <label>WhatsApp group invite link <Vis to="paid" /> <input name="whatsapp_group" defaultValue={d.WhatsAppGroup || ''} placeholder="https://chat.whatsapp.com/…" />
          <span className="hint">The trek's permanent WhatsApp group (Group info → Invite via link → Copy link). Never shown on the website: only trekkers who have paid get it, in their confirmation message. Turn on "Approve new members" in the group.</span></label>

        <Section title="Visibility on the website" />
        <label>Keep this trek a secret until <Vis to="public" /> <input type="datetime-local" name="reveal_at" defaultValue={d.RevealField || ''} />
          <span className="hint">Indian time. Until then the website shows a mystery card with no name, photo or link, and bookings are refused. At this time the trek appears by itself. Leave blank to show it now.</span></label>
        <label className="check"><input type="checkbox" name="active" defaultChecked={t.Active} /> Visible to trekkers</label>
        <span className="hint">Untick to take the whole trek (and all its dates) off the website.</span>
        <button className="btn" disabled={busy}>Save trek</button>
      </form>

      {!isNew && (
        <>
          <div className="c-head">
            <h2>Dates of this trek</h2>
            <span className="head-actions">
              <Link className="btn small ghost" to={`/admin/events?trek=${t.ID}&show=all`}>Manage in Events</Link>
              <Link className="btn small" to={`/admin/events/new?trek=${t.ID}`}>+ Add a date</Link>
            </span>
          </div>
          <p className="muted small">Each date is an event. Open one to change its seats, lead or booking time, publish it, or see its registrations.</p>
          <div className="table-wrap">
            <table className="table">
              <tbody>
                <tr><th>Date</th><th>Status</th><th>Seats confirmed</th><th>Registrations</th><th>Lead</th><th /></tr>
                {d.Batches && d.Batches.length
                  ? d.Batches.map((b) => (
                    <tr key={b.ID} className={b.StartDate < d.Today ? 'past' : undefined}>
                      <td><strong>{fmtDate(b.StartDate)}</strong>{b.StartDate < d.Today ? <span className="muted small"> (past)</span> : null}</td>
                      <td><span className={`status ${b.Status}`}>{b.Status === 'live' ? 'published' : b.Status}</span></td>
                      <td>{b.Taken} / {b.Seats}</td>
                      <td>{b.Bookings ? <Link to={`/admin/registrations?trek=${t.ID}&event=${b.ID}`}>{b.Bookings}</Link> : 0}</td>
                      <td>{b.LeadName || <span className="muted">not assigned</span>}</td>
                      <td><Link to={`/admin/events/${b.ID}`}>Open event →</Link></td>
                    </tr>
                  ))
                  : <tr><td colSpan={6} className="muted">No dates yet. <Link to={`/admin/events/new?trek=${t.ID}`}>Add the first date</Link>.</td></tr>}
              </tbody>
            </table>
          </div>

          <section className="panel danger-zone">
            <strong>Delete this trek</strong>
            {(d.Batches || []).some((b) => b.Bookings > 0) ? (
              <p className="muted small">This trek has bookings, so it can't be deleted (that would lose booking and payment records). To take it off the site, untick "Visible to trekkers" and save.</p>
            ) : (
              <>
                <p className="muted small">Removes the trek and all its dates for good. Enquiries about it are kept. This can't be undone.</p>
                <form onSubmit={submit(`/admin/treks/${t.ID}/delete`, { confirm: `Delete ${t.Name} and all its dates? This can't be undone.` })} className="inline">
                  <button className="btn small act-rejected">Delete trek</button>
                </form>
              </>
            )}
          </section>
        </>
      )}
    </>
  );
}
