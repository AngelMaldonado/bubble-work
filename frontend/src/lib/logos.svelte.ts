// Brands, for when what is documented belongs to someone.
//
// The index — slug, title and brand colour — loads once and whole, because it
// is searched; each logo's drawing is fetched only when it has to be drawn.
// The other way round (every drawing up front) would be five megabytes to
// show three tiles.
export type Brand = { slug: string; title: string; hex: string };

class Logos {
  all = $state<Brand[]>([]);
  private asked = false;

  /** Idempotent: the gallery and the picker each call it, and two requests
   *  for the same index are one too many. */
  async load() {
    if (this.asked) return;
    this.asked = true;
    try {
      this.all = await fetch('/logos/index.json').then((r) => r.json());
    } catch {
      this.all = [];
    }
  }

  /** Is this name a brand we know?
   *
   *  Loose comparison — no spaces, no dots, no capitals — because nobody types
   *  "DigitalOcean" the same way twice, and the provider is typed by hand.
   *  Exact, not by containment: "Amazon Web Services" must find AWS, but
   *  "my vps" should not find "VPS Server Co" and paint someone else's logo. */
  find(name: string): Brand | null {
    const key = flat(name);
    if (!key) return null;
    return this.all.find((b) => flat(b.title) === key || flat(b.slug) === key) ?? null;
  }
}

const flat = (s: string) => s.toLowerCase().replace(/[^a-z0-9]/g, '');

export const logos = new Logos();
