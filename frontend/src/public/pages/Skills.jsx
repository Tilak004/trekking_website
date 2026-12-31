import { Link } from 'react-router-dom';
import { PageState } from '../../components/common.jsx';
import { usePage, useTitle } from '../../lib/usePage.js';
import PageShell from '../PageShell.jsx';

// What our trek leads teach on the trail. The FAQs come from the server, which
// also publishes them as structured data for search and AI answer engines.

const SKILLS = [
  ['Parts of a compass', 'The baseplate, the needle, the rotating bezel, the orienting arrow and the direction-of-travel arrow: what each one does and how they work together.'],
  ['Using a compass', 'Finding north, taking a bearing, following it across open ground, and turning the map so it lines up with the land around you.'],
  ['Topographical maps', 'Reading contour lines to tell how high and how steep the ground is, spotting ridges, valleys and streams, and matching the map to what you see.'],
  ['Natural navigation', 'Finding direction without a compass or phone, from the sun, shadows and the stars.'],
  ['Basic first aid', 'What to do for the common trail problems: cuts and scrapes, blisters, sprains, cramps, dehydration and heat exhaustion.'],
  ['How to survive', 'What to do if you get separated from the group: stay calm, stay put, keep warm and dry, save water and phone battery, and signal for help.'],
];

export default function Skills() {
  const page = usePage();
  const d = page.data;
  useTitle('Map reading & navigation on treks near Bangalore');

  const hero = (
    <section className="banner short" style={{ backgroundImage: "url('/photos/gallery/WhatsApp Image 2026-10-15 at 5.30.42 PM.jpeg')" }}>
      <div className="wrap banner-inner">
        <h1>Map reading &amp; navigation</h1>
        <p className="banner-sub">Learn to read a map, use a compass and find your way on adventurous treks near Bangalore, taught on the trail by leads trained in the NCC.</p>
      </div>
    </section>
  );
  if (!d) return <PageShell hero={hero}><PageState page={page} /></PageShell>;
  const treks = d.Treks || [];
  const faqs = d.FAQs || [];

  return (
    <PageShell hero={hero}>
      <section className="about-story single">
        <div>
          <h2>More than a walk up a hill</h2>
          <p>On our treks you don't just follow the person in front. Along the way, at rest stops and viewpoints, our trek leads show you how to read the land and find your way: the same skills we learned in the NCC (National Cadet Corps) and have kept using on every trail since.</p>
          <p>We've taught them on every trek we've run so far, and we'll keep doing it on all our treks. It's part of the trek, at no extra cost, and you don't need any experience.</p>
        </div>
      </section>

      <section className="section">
        <div className="section-head">
          <h2>What you'll learn</h2>
        </div>
        <div className="about-values skills-grid">
          {SKILLS.map(([title, text]) => <div key={title}><strong>{title}</strong><span>{text}</span></div>)}
        </div>
      </section>

      <section className="section">
        <div className="section-head">
          <h2>How it works</h2>
        </div>
        <ol className="steps">
          <li><strong>Book a trek</strong><span>Pick any of our weekend treks from Bangalore. Beginners are welcome.</span></li>
          <li><strong>Learn on the trail</strong><span>Your lead teaches as you walk, with a compass and map, at stops along the way.</span></li>
          <li><strong>Try it yourself</strong><span>Take a bearing, find your spot on the map and work out north from the sun.</span></li>
          <li><strong>Head home more confident</strong><span>With skills you can use on every trek after this one.</span></li>
        </ol>
      </section>

      {treks.length > 0 && (
        <section className="section">
          <div className="section-head">
            <h2>Adventurous treks near Bangalore to practise on</h2>
          </div>
          <ul className="skills-treks">
            {treks.map((t) => (
              <li key={t.Slug}>
                <Link to={`/treks/${t.Slug}`}><b>{t.Name}</b></Link>
                <span className="muted">{[t.Difficulty, t.Region].filter(Boolean).join(' · ')}</span>
              </li>
            ))}
          </ul>
          <p className="muted">See what it looks like on our <Link to="/completed-treks">completed treks</Link>, and read <Link to="/about">how we started</Link>.</p>
        </section>
      )}

      {faqs.length > 0 && (
        <section className="section">
          <div className="section-head">
            <h2>Questions, answered</h2>
          </div>
          <div className="faqs">
            {faqs.map(([q, a]) => <details key={q}><summary>{q}</summary><p>{a}</p></details>)}
          </div>
        </section>
      )}

      <section className="section skills-cta">
        <Link className="btn big" to="/#treks">See our treks</Link>
      </section>
    </PageShell>
  );
}
