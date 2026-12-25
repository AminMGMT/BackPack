/* What moves in the air for each holiday, on one canvas over the page. */
const rnd = (a, b) => a + Math.random() * (b - a);
const pick = list => list[Math.random() * list.length | 0];

/* A field of things falling (vy > 0) or rising (vy < 0), each drawn about 0,0. */
function drift({ per, max, make, draw, from }) {
  let items = [], w = 0, h = 0;
  const spawn = first => {
    const p = { ...make(), x: rnd(0, w), age: rnd(0, 9) };
    p.y = first ? rnd(0, h) : from ? from(h) : (p.vy < 0 ? h + 30 : -30);
    return p;
  };
  return {
    size(W, H) { w = W; h = H; items = Array.from({ length: Math.round(Math.min(max, W / per)) }, () => spawn(true)); },
    step(c, dt, light) {
      items.forEach((p, i) => {
        p.age += dt; p.y += p.vy * dt; p.x += (p.vx || 0) * dt;
        const x = p.x + Math.sin(p.age) * (p.sway || 0);
        if (p.y > h + 40 || p.y < -90 || x < -90 || x > w + 90) {
          items[i] = spawn(false);
          if (p.vx) items[i].x = items[i].vx > 0 ? -40 : w + 40;
          return;
        }
        c.save(); c.translate(x, p.y); if (p.spin) c.rotate(p.age * p.spin); draw(c, p, light); c.restore();
      });
    },
  };
}

const dot = (c, r) => { c.beginPath(); c.arc(0, 0, r, 0, 7); c.fill(); };

const snow = () => drift({ per: 11, max: 130, make: () => ({ r: rnd(1, 3.2), vy: rnd(22, 60), sway: rnd(8, 26) }),
  draw(c, p, light) { c.fillStyle = light ? '#8fb1d6' : '#ffffff'; c.globalAlpha = .75; dot(c, p.r); } });

const petals = () => drift({ per: 36, max: 36,
  make: () => ({ r: rnd(3, 6), vy: rnd(18, 40), sway: rnd(20, 46), spin: rnd(-1.2, 1.2), hue: pick(['#f6a9c0', '#f9c6d3', '#ffffff', '#9ed88a']) }),
  draw(c, p) { c.fillStyle = p.hue; c.globalAlpha = .8; c.beginPath(); c.ellipse(0, 0, p.r, p.r * .55, 0, 0, 7); c.fill(); } });

const bats = () => drift({ per: 140, max: 9, from: h => rnd(60, h * .7),
  make: () => ({ r: rnd(8, 17), vy: rnd(-6, 6), vx: rnd(30, 80) * pick([1, -1]), sway: rnd(14, 40), flap: rnd(5, 9) }),
  draw(c, p, light) {
    const f = Math.sin(p.age * p.flap) * .5 * p.r, r = p.r;
    c.fillStyle = light ? '#2b2436' : '#8d7bb5'; c.globalAlpha = .8;
    c.beginPath();
    for (const s of [1, -1]) {
      c.moveTo(0, -r * .2);
      c.quadraticCurveTo(s * r * .7, -r * .7 - f, s * r * 1.6, -r * .2 - f);
      c.quadraticCurveTo(s * r * 1.15, 0, s * r * 1.05, r * .3 - f * .4);
      c.quadraticCurveTo(s * r * .75, 0, s * r * .55, r * .35);
      c.quadraticCurveTo(s * r * .3, r * .1, 0, r * .4);
    }
    c.fill(); dot(c, r * .24);
  } });

const paper = hues => drift({ per: 28, max: 50,
  make: () => ({ r: rnd(2.5, 5), vy: rnd(24, 52), sway: rnd(10, 30), spin: rnd(-3, 3), hue: pick(hues) }),
  draw(c, p) { c.fillStyle = p.hue; c.globalAlpha = .85; c.fillRect(-p.r / 2, -p.r, p.r, p.r * 2 * Math.abs(Math.cos(p.age * 2))); } });

const seeds = () => drift({ per: 60, max: 22,
  make: () => ({ r: rnd(3, 5.5), vy: rnd(14, 34), sway: rnd(6, 18), spin: rnd(-1.5, 1.5) }),
  draw(c, p) {
    c.fillStyle = '#d0314d'; c.globalAlpha = .9;
    c.beginPath(); c.moveTo(0, -p.r); c.bezierCurveTo(p.r, -p.r * .4, p.r * .8, p.r, 0, p.r); c.bezierCurveTo(-p.r * .8, p.r, -p.r, -p.r * .4, 0, -p.r); c.fill();
    c.fillStyle = '#ffb3bf'; c.globalAlpha = .8; c.beginPath(); c.arc(-p.r * .25, -p.r * .2, p.r * .22, 0, 7); c.fill();
  } });

/* Stars that stay where they are and twinkle. */
function stars() {
  let list = [], age = 0;
  return {
    size(w, h) { list = Array.from({ length: Math.round(Math.min(90, w / 16)) }, () => ({ x: rnd(0, w), y: rnd(0, h), r: rnd(.6, 1.8), s: rnd(.8, 2.6), o: rnd(0, 7) })); },
    step(c, dt, light) {
      age += dt;
      c.fillStyle = light ? '#6b7bb0' : '#fff4cf';
      for (const s of list) { c.globalAlpha = .25 + .55 * Math.abs(Math.sin(age * s.s + s.o)); c.beginPath(); c.arc(s.x, s.y, s.r, 0, 7); c.fill(); }
    },
  };
}

const HUES = ['#f4c542', '#ff6b6b', '#5ad1ff', '#9dff8a', '#d59bff', '#ffffff'];

/* Sparks thrown from a point. */
function sparks() {
  let list = [];
  return {
    burst(x, y, hues = HUES) {
      const n = 60, force = 190;
      const hue = pick(hues);
      for (let i = 0; i < n; i++) {
        const a = rnd(0, 7), v = rnd(.2, 1) * force;
        list.push({ x, y, vx: Math.cos(a) * v, vy: Math.sin(a) * v, life: rnd(.7, 1.5), hue: Math.random() < .75 ? hue : pick(hues) });
      }
    },
    step(c, dt) {
      list = list.filter(p => (p.life -= dt) > 0);
      for (const p of list) {
        p.vy += 90 * dt; p.vx *= .985; p.vy *= .985; p.x += p.vx * dt; p.y += p.vy * dt;
        c.globalAlpha = Math.min(1, p.life); c.strokeStyle = p.hue; c.lineWidth = 2;
        c.beginPath(); c.moveTo(p.x, p.y); c.lineTo(p.x - p.vx * .035, p.y - p.vy * .035); c.stroke();
      }
    },
  };
}

/* Rockets that climb and open. */
function fireworks(spark, every, hues) {
  let rockets = [], w = 0, h = 0, wait = .2;
  return {
    size(W, H) { w = W; h = H; },
    step(c, dt) {
      if ((wait -= dt) <= 0) { wait = rnd(every * .5, every * 1.5); rockets.push({ x: rnd(w * .08, w * .92), y: h, to: rnd(h * .1, h * .5) }); }
      rockets = rockets.filter(r => {
        r.y -= 520 * dt;
        c.globalAlpha = .9; c.fillStyle = '#ffe7a8'; c.fillRect(r.x, r.y, 2, 12);
        if (r.y > r.to) return true;
        spark.burst(r.x, r.y, hues);
        return false;
      });
    },
  };
}

const balloons = () => drift({ per: 130, max: 9,
  make: () => ({ r: rnd(10, 17), vy: -rnd(22, 46), sway: rnd(8, 22), hue: pick(['#e5484d', '#4d9cf0', '#f4c542', '#3fbf6f', '#b07cf0']) }),
  draw(c, p) {
    c.globalAlpha = .85; c.fillStyle = p.hue; c.beginPath(); c.ellipse(0, 0, p.r * .82, p.r, 0, 0, 7); c.fill();
    c.beginPath(); c.moveTo(-3, p.r + 4); c.lineTo(3, p.r + 4); c.lineTo(0, p.r - 2); c.fill();
    c.strokeStyle = '#a1a1a6'; c.lineWidth = 1; c.beginPath(); c.moveTo(0, p.r + 4);
    c.quadraticCurveTo(Math.sin(p.age * 2) * 8, p.r + 18, 0, p.r + 34); c.stroke();
    c.fillStyle = '#fff'; c.globalAlpha = .35; c.beginPath(); c.ellipse(-p.r * .3, -p.r * .35, p.r * .14, p.r * .28, .5, 0, 7); c.fill();
  } });

const birds = () => drift({ per: 110, max: 11,
  make: () => ({ r: rnd(6, 13), vy: -rnd(8, 26), vx: rnd(22, 55), sway: rnd(4, 14), flap: rnd(4, 7) }),
  draw(c, p, light) {
    const f = Math.sin(p.age * p.flap) * p.r * .55;
    c.strokeStyle = light ? '#2b5f7d' : '#dff4ff'; c.lineWidth = 2; c.lineCap = 'round'; c.globalAlpha = .8;
    c.beginPath(); c.moveTo(-p.r, -f); c.quadraticCurveTo(-p.r * .4, -p.r * .5 - f * .3, 0, 0);
    c.quadraticCurveTo(p.r * .4, -p.r * .5 - f * .3, p.r, -f); c.stroke();
  } });

const words = () => drift({ per: 120, max: 12,
  make: () => ({ vy: rnd(14, 30), text: pick(['آزادی', 'freedom', 'open', 'دسترسی آزاد', '{ }', 'https://', '1010']), r: rnd(11, 15) }),
  draw(c, p) { c.font = `${p.r}px system-ui`; c.fillStyle = '#2bb3d6'; c.globalAlpha = .42; c.fillText(p.text, 0, 0); } });

const embers = () => drift({ per: 16, max: 80, from: h => h + rnd(0, 40),
  make: () => ({ r: rnd(.8, 2.4), vy: -rnd(30, 95), sway: rnd(6, 24), hue: pick(['#ffb02e', '#ff6a2b', '#ffd86b']) }),
  draw(c, p) { c.fillStyle = p.hue; c.globalAlpha = .8; dot(c, p.r); } });

const leaves = () => drift({ per: 32, max: 42,
  make: () => ({ r: rnd(6, 11), vy: rnd(22, 52), sway: rnd(24, 60), spin: rnd(-1.4, 1.4), hue: pick(['#d9731f', '#c0392b', '#e3a126', '#8c5a2b', '#b9481d']) }),
  draw(c, p) {
    const r = p.r;
    c.globalAlpha = .85; c.fillStyle = p.hue; c.beginPath(); c.moveTo(0, -r);
    c.bezierCurveTo(r * 1.1, -r * .4, r * .8, r * .6, 0, r); c.bezierCurveTo(-r * .8, r * .6, -r * 1.1, -r * .4, 0, -r); c.fill();
    c.strokeStyle = '#5a3418'; c.lineWidth = 1; c.beginPath(); c.moveTo(0, -r * .7); c.lineTo(0, r * 1.35); c.stroke();
  } });

/* Columns of zeros and ones coming down. */
function rain() {
  let cols = [], h = 0;
  return {
    size(w, H) { h = H; cols = Array.from({ length: Math.ceil(w / 34) }, (_, i) => ({ x: i * 34 + 8, y: rnd(-H, H), v: rnd(50, 150), t: Array.from({ length: 12 }, () => pick('01{}<>/$#')) })); },
    step(c, dt, light) {
      c.font = '12px ui-monospace, Menlo, monospace'; c.fillStyle = light ? '#1a7f37' : '#39d353';
      for (const col of cols) {
        col.y += col.v * dt;
        if (col.y - 180 > h) col.y = rnd(-200, 0);
        if (Math.random() < .08) col.t[Math.random() * 12 | 0] = pick('01{}<>/$#');
        col.t.forEach((ch, i) => { c.globalAlpha = .26 * (1 - i / 12); c.fillText(ch, col.x, col.y - i * 15); });
      }
    },
  };
}

const SKY = {
  christmas: () => [snow()],
  halloween: () => [bats()],
  nowruz: () => [petals()],
  lunar: s => [paper(['#f0b93a', '#f0b93a', '#d6252f']), fireworks(s, 5, ['#f0b93a', '#ff5a4d'])],
  yalda: () => [stars(), seeds()],
  newyear: s => [stars(), fireworks(s, .8)],
  birthday: () => [paper(HUES), balloons()],
  freedom: () => [words(), birds()],
  suri: s => [embers(), fireworks(s, 3.5, ['#ffb02e', '#ff6a2b', '#ffd86b'])],
  mehregan: () => [leaves()],
  programmer: () => [rain()],
};

/* Runs one season on the canvas until it is taken off the page. */
export function startSky(canvas, id) {
  const c = canvas.getContext('2d'), spark = sparks(), layers = [...SKY[id](spark), spark];
  let w = 0, h = 0, last = 0, raf = 0;
  const size = () => {
    const d = Math.min(2, window.devicePixelRatio || 1);
    w = window.innerWidth; h = window.innerHeight;
    canvas.width = w * d; canvas.height = h * d;
    c.setTransform(d, 0, 0, d, 0, 0);
    layers.forEach(l => l.size?.(w, h));
  };
  size();
  window.addEventListener('resize', size, { passive: true });
  const frame = now => {
    raf = requestAnimationFrame(frame);
    if (now - last < 30) return;      /* thirty a second is plenty for weather */
    const dt = Math.min(.06, (now - (last || now)) / 1000);
    last = now;
    const light = document.body.dataset.t === 'light';
    c.clearRect(0, 0, w, h);
    for (const l of layers) { c.save(); l.step(c, dt, light); c.restore(); }
  };
  raf = requestAnimationFrame(frame);
  return {
    stop() { cancelAnimationFrame(raf); window.removeEventListener('resize', size); },
  };
}
