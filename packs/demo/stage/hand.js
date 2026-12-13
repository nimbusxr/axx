// The hand that works a phone, as a model of a hand: turned as the phone is
// turned, its forefinger out and its tip where the run touched the screen,
// sketched in pencil, and seen through: a pencil's line along its edges,
// soft graphite where it is in shade and where one part of it is close
// before another, its nails and the wrinkles of its joints, and going to
// nothing toward the wrist. It is as
// large beside the phone as a hand is, and comes as the hand of someone who
// holds the phone in the other: from the lower right, seen from above. The
// model and the library that draws it are not axx's: they are downloaded
// once and served from axx's cache (hand.go). The phone's scene
// (footage.js) says where the finger is and how it shows; without this
// script it draws a pointer itself.
//
// Like everything on the stage, what is drawn is worked out from the moment
// asked for, and nothing here keeps a clock.
import * as THREE from './three.module.js';

const S = window.axxStage;
const deg = Math.PI / 180;

// The model's fingers, by the names WebXR gives a hand's joints, from the
// palm out to the tip.
const chain = (finger) => ['metacarpal', 'phalanx-proximal', 'phalanx-intermediate', 'phalanx-distal', 'tip'].map((part) => finger + '-finger-' + part);
const fingers = { index: chain('index'), middle: chain('middle'), ring: chain('ring'), pinky: chain('pinky') };
const thumb = ['thumb-metacarpal', 'thumb-phalanx-proximal', 'thumb-phalanx-distal', 'thumb-tip'];

// How the hand is held, in degrees: how far each joint of a finger bends,
// from the one in the palm out. The forefinger is out, hardly bent; the
// others hang loosely curled, each a little more than the one before it,
// as a hand at ease holds them; the thumb lies easy beside them.
const held = {
	index: [0, 7, 11, 7],
	middle: [0, 46, 56, 30],
	ring: [0, 55, 62, 34],
	pinky: [0, 60, 64, 36],
	thumb: [20, 16, 16],
};
// As it touches, the forefinger gives a little.
const touching = { index: [0, 12, 18, 11] };

// What the hand looks like: the graphite it is drawn in, the white it is a
// veil of, and where its light comes from, as the viewer sees it.
const look = { pencil: [0.16, 0.155, 0.16], white: [1.0, 0.995, 0.985], light: [-0.55, 0.6, 0.58] };

// How it is drawn: how dark and how wide its lines are, how far they wander
// and how strongly each is drawn again, how much graphite its shade is
// (tone) and how rough that is, how much of a white veil the hand is, how
// strong the pale line beside the pencil's, how dark the line of what is
// marked on it (its wrinkles, its nails), and how deep those are in its
// skin (groove).
// How far past its tip joint the forefinger touches: see where it is placed.
const REACH = 0.36;
const style = { lineDark: 0.75, lineWide: 0.8, wobble: 0.6, second: 0.2, tone: 0.55, rough: 0.2, veil: 0.06, halo: 0.28, marksDark: 0.4, groove: 0.9 };

// The hand is drawn first as what it is made of at each point of the
// picture (which way its skin faces, and how far it is), and what is marked
// on it (the wrinkles of its joints, its nails), at twice the picture's size
// so that its lines are smooth; this draws the picture from that, as a
// hand is sketched in pencil. Its form is in its shading: soft graphite
// where the skin turns from the light, deeper where one part of the hand is
// close before another (between the fingers, under the knuckles) and toward
// its edge. Where the light is on it there is next to nothing: the screen
// shows through. What is marked on it is in its skin, not on it: a wrinkle
// is shaded on its side away from the light, and takes a little light on
// the other. A pencil's line goes along its edges, heavier on the side in
// shade, and is not quite where it should be, nor as dark all along. Toward
// the wrist it comes apart, in streaks along the arm, and is gone. Nothing
// of it moves by itself: it is the same for the same hand in the same place.
const sketch = {
	vertex: 'varying vec2 at;\nvoid main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }',
	fragment: `
		precision highp float;
		uniform sampler2D faces;
		uniform sampler2D depths;
		uniform sampler2D marks;
		uniform vec2 pixel;
		uniform float fine;
		uniform vec2 tip;
		uniform vec2 wrist;
		uniform vec3 pencil;
		uniform vec3 white;
		uniform vec3 light;
		uniform float lineDark, lineWide, wobble, second, tone, rough, veil, halo, marksDark, groove;
		varying vec2 at;
		float hash(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
		float noise(vec2 p) {
			vec2 i = floor(p), f = fract(p);
			f = f * f * (3.0 - 2.0 * f);
			return mix(mix(hash(i), hash(i + vec2(1.0, 0.0)), f.x), mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), f.x), f.y);
		}
		float line(vec2 uv, float wide) {
			vec2 o = pixel * wide;
			vec4 r = texture2D(faces, uv + vec2(o.x, 0.0)), l = texture2D(faces, uv - vec2(o.x, 0.0));
			vec4 u = texture2D(faces, uv + vec2(0.0, o.y)), d = texture2D(faces, uv - vec2(0.0, o.y));
			float ends = abs(r.a - l.a) + abs(u.a - d.a);
			float before = abs(texture2D(depths, uv + vec2(o.x, 0.0)).r - texture2D(depths, uv - vec2(o.x, 0.0)).r)
				+ abs(texture2D(depths, uv + vec2(0.0, o.y)).r - texture2D(depths, uv - vec2(0.0, o.y)).r);
			float on = min(min(r.a, l.a), min(u.a, d.a));
			return clamp(ends + on * smoothstep(0.005, 0.018, before), 0.0, 1.0);
		}
		// How much of the hand is close before a point of it: what is in a
		// hollow, or behind a finger, is in shade.
		float hollow(vec2 uv, float wide) {
			float here = texture2D(depths, uv).r, sum = 0.0;
			for (int i = 0; i < 14; i++) {
				float a = float(i) * 2.399963, r = wide * sqrt((float(i) + 0.5) / 14.0);
				vec2 s = uv + vec2(cos(a), sin(a)) * r * pixel;
				sum += clamp((here - texture2D(depths, s).r) / 0.011, 0.0, 1.0) * step(0.5, texture2D(faces, s).a);
			}
			return sum / 14.0;
		}
		// What is marked on the hand, softly: how deep a fold of its skin is.
		float fold(vec2 uv) {
			vec2 o = pixel * 1.3 * fine;
			return (texture2D(marks, uv).a * 2.0 + texture2D(marks, uv + vec2(o.x, 0.0)).a + texture2D(marks, uv - vec2(o.x, 0.0)).a
				+ texture2D(marks, uv + vec2(0.0, o.y)).a + texture2D(marks, uv - vec2(0.0, o.y)).a) / 6.0;
		}
		void main() {
			vec2 p = at / pixel / fine;
			vec2 wander = (vec2(noise(p / 42.0), noise(p / 42.0 + 7.3)) - 0.5) * 2.0 * wobble * fine * pixel;
			vec2 again = (vec2(noise(p / 24.0 + 3.1), noise(p / 24.0 + 11.7)) - 0.5) * 3.6 * wobble * fine * pixel;
			vec2 third = (vec2(noise(p / 31.0 + 13.1), noise(p / 31.0 + 4.7)) - 0.5) * 5.0 * wobble * fine * pixel;
			vec4 c = texture2D(faces, at);
			float on = smoothstep(0.3, 0.9, c.a);
			vec3 flat_ = c.a > 0.004 ? normalize(c.rgb / c.a * 2.0 - 1.0) : vec3(0.0, 0.0, 1.0);
			// A fold is in the skin, not on it: its one side turns from the
			// light and its other to it, as the sides of a groove do.
			vec2 g = pixel * 2.2 * fine, m = at + wander;
			float folded = fold(m);
			vec2 slope = vec2(fold(m + vec2(g.x, 0.0)) - fold(m - vec2(g.x, 0.0)), fold(m + vec2(0.0, g.y)) - fold(m - vec2(0.0, g.y)));
			vec3 n = normalize(flat_ + vec3(slope * groove, 0.0));
			float fall = dot(n, normalize(light));
			float raised = max(0.0, fall - dot(flat_, normalize(light)));
			float deep = hollow(at, 17.0 * fine);
			float turned = pow(1.0 - clamp(flat_.z, 0.0, 1.0), 2.4);
			// How dark it is, in graphite that has the tooth of the paper and
			// the slant of the strokes it was laid in.
			float dark = clamp(smoothstep(0.42, -0.5, fall) * 0.72 + deep * 0.85 + turned * 0.34 + folded * 0.2 * min(groove, 1.5), 0.0, 1.0) * on;
			vec2 h = vec2(dot(p, vec2(0.78, 0.62)), dot(p, vec2(-0.62, 0.78)));
			float tooth = 0.6 * noise(vec2(h.x / 38.0, h.y / 1.25)) + 0.4 * noise(p / 1.15);
			float graphite = dark * tone * (1.0 - rough * (1.0 - tooth));
			// Its lines: heavier where it is in shade.
			float press = 0.5 + 0.5 * noise(p / 10.0);
			float weight = mix(0.6, 1.25, smoothstep(0.5, -0.3, fall));
			float edges = max(line(at + wander, 0.7 * fine * weight * lineWide), second * max(line(at + again, 0.6 * fine * lineWide), 0.7 * line(at + third, 0.55 * fine * lineWide)));
			float marked = max(smoothstep(0.3, 0.75, folded), second * texture2D(marks, at + again).a);
			float ink = clamp(graphite + edges * (0.55 + 0.45 * press) * lineDark + marked * (0.5 + 0.5 * press) * marksDark, 0.0, 0.92);
			// Under the pencil: the breath of white the whole hand is, more
			// where a fold takes the light, and a pale line beside the
			// pencil's, which shows the hand against what is dark.
			float under = clamp(c.a * (veil + raised * 0.45) + line(at + wander, 2.2 * fine) * halo, 0.0, 1.0);
			// Toward the wrist it comes apart: along the arm from the finger's
			// tip, less and less of it is there, in streaks that run with the arm.
			vec2 from = tip / pixel / fine, to = wrist / pixel / fine;
			vec2 arm = normalize(to - from);
			float gone = smoothstep(0.52 * length(to - from), 1.12 * length(to - from), dot(p - from, arm));
			vec2 q = vec2(dot(p, arm), dot(p, vec2(-arm.y, arm.x)));
			float grain = 0.7 * noise(vec2(q.x / 85.0, q.y / 9.0)) + 0.3 * noise(vec2(q.x / 34.0, q.y / 4.0));
			float left = smoothstep(gone * 1.2 - 0.34, gone * 1.2 + 0.12, grain) * pow(1.0 - gone, 1.4);
			gl_FragColor = vec4(pencil * ink + white * under * (1.0 - ink), ink + under * (1.0 - ink)) * left;
		}`,
};

// smooth makes the model's surface finer and rounder: each of its
// triangles becomes four, each new point halfway along an edge and pushed
// out to where a round surface through the edge's ends would be (by the way
// the skin faces at each end). The model is of few points, and a hand drawn
// from it as it is has corners. Each new point is held by the joints its
// edge's ends are held by.
function smooth(model) {
	const count = model.position.length / 3;
	const position = Array.from(model.position), normal = Array.from(model.normal);
	const joints = Array.from(model.joints), weights = Array.from(model.weights);
	const made = new Map(), index = [];
	const between = (a, b) => {
		const key = a < b ? a * 1e6 + b : b * 1e6 + a;
		if (made.has(key)) return made.get(key);
		const at = position.length / 3, P = [0, 0, 0], N = [0, 0, 0];
		for (let i = 0; i < 3; i++) { P[i] = (position[a * 3 + i] + position[b * 3 + i]) / 2; N[i] = normal[a * 3 + i] + normal[b * 3 + i]; }
		// Onto the plane the skin lies in at each end, and halfway between.
		const out = [0, 0, 0];
		for (const end of [a, b]) {
			let off = 0;
			for (let i = 0; i < 3; i++) off += (P[i] - position[end * 3 + i]) * normal[end * 3 + i];
			for (let i = 0; i < 3; i++) out[i] += (P[i] - off * normal[end * 3 + i]) / 2;
		}
		const length = Math.hypot(N[0], N[1], N[2]) || 1;
		for (let i = 0; i < 3; i++) { position.push(P[i] + (out[i] - P[i]) * 0.7); normal.push(N[i] / length); }
		const held = new Map();
		for (const end of [a, b]) for (let i = 0; i < 4; i++) held.set(joints[end * 4 + i], (held.get(joints[end * 4 + i]) || 0) + weights[end * 4 + i] / 2);
		const most = [...held].sort((x, y) => y[1] - x[1]).slice(0, 4), sum = most.reduce((n, m) => n + m[1], 0) || 1;
		for (let i = 0; i < 4; i++) { joints.push(most[i] ? most[i][0] : 0); weights.push(most[i] ? most[i][1] / sum : 0); }
		made.set(key, at);
		return at;
	};
	for (let t = 0; t < model.index.length; t += 3) {
		const a = model.index[t], b = model.index[t + 1], c = model.index[t + 2];
		const ab = between(a, b), bc = between(b, c), ca = between(c, a);
		index.push(a, ab, ca, ab, b, bc, ca, bc, c, ab, bc, ca);
	}
	return { ...model, position: new Float32Array(position), normal: new Float32Array(normal), joints: new Uint16Array(joints), weights: new Float32Array(weights), index: new Uint32Array(index), was: count };
}

// read takes the model apart: a binary glTF file of one skinned mesh.
function read(buffer) {
	const view = new DataView(buffer);
	if (view.getUint32(0, true) !== 0x46546c67) throw new Error('the hand is no glTF file');
	const length = view.getUint32(12, true);
	const json = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 20, length)));
	const bin = 20 + length + 8;
	const sizes = { SCALAR: 1, VEC2: 2, VEC3: 3, VEC4: 4, MAT4: 16 };
	const types = { 5121: Uint8Array, 5123: Uint16Array, 5125: Uint32Array, 5126: Float32Array };
	const values = (i) => {
		const a = json.accessors[i], v = json.bufferViews[a.bufferView], T = types[a.componentType];
		const start = bin + (v.byteOffset || 0) + (a.byteOffset || 0);
		return new T(buffer.slice(start, start + a.count * sizes[a.type] * T.BYTES_PER_ELEMENT));
	};
	const part = json.meshes[0].primitives[0], skin = json.skins[0];
	return {
		position: values(part.attributes.POSITION), normal: values(part.attributes.NORMAL),
		joints: values(part.attributes.JOINTS_0), weights: values(part.attributes.WEIGHTS_0), index: values(part.indices),
		inverse: values(skin.inverseBindMatrices),
		bones: skin.joints.map((n) => json.nodes[n]),
	};
}

// knuckled gives the model's fingers their joints: the model's are smooth
// tubes, and a finger is thicker at its joints, on its back, as is the back
// of the hand at its knuckles. Each point of the skin on the back of a
// joint is moved out a little, and the way the skin faces is worked out
// again from where its points now are.
function knuckled(model) {
	const at = Object.fromEntries(model.bones.map((b) => [b.name, new THREE.Vector3().fromArray(b.translation || [0, 0, 0])]));
	// The back of a finger at a joint is the joint's own up.
	const back = Object.fromEntries(model.bones.map((b) => [b.name, new THREE.Vector3(0, 1, 0).applyQuaternion(new THREE.Quaternion().fromArray(b.rotation || [0, 0, 0, 1]))]));
	const position = Float32Array.from(model.position), count = position.length / 3;
	const bulges = [];
	for (const names of Object.values(fingers)) {
		const [, knuckle, middle, last, end] = names;
		// Each: where it is, the line of its finger there, how far it stands
		// out, how long it is along the finger, and how far from the
		// finger's line its skin is at most.
		bulges.push({ at: at[knuckle], up: back[knuckle], along: at[middle].clone().sub(at[knuckle]).normalize(), high: 0.0017, long: 0.0075, wide: 0.014 });
		bulges.push({ at: at[middle], up: back[middle], along: at[last].clone().sub(at[middle]).normalize(), high: 0.001, long: 0.0048, wide: 0.0105 });
		bulges.push({ at: at[last], up: back[last], along: at[end].clone().sub(at[last]).normalize(), high: 0.00055, long: 0.0036, wide: 0.0095 });
	}
	// The thumb's two joints.
	bulges.push({ at: at[thumb[1]], up: back[thumb[1]], along: at[thumb[2]].clone().sub(at[thumb[1]]).normalize(), high: 0.0013, long: 0.006, wide: 0.013 });
	bulges.push({ at: at[thumb[2]], up: back[thumb[2]], along: at[thumb[3]].clone().sub(at[thumb[2]]).normalize(), high: 0.0008, long: 0.0045, wide: 0.012 });
	const v = new THREE.Vector3(), r = new THREE.Vector3();
	for (let i = 0; i < count; i++) {
		let move = 0;
		for (const b of bulges) {
			v.fromArray(model.position, i * 3).sub(b.at);
			const a = v.dot(b.along);
			if (Math.abs(a) > b.long * 2.6) continue;
			r.copy(v).addScaledVector(b.along, -a);
			const far = r.length();
			if (far > b.wide || far < 1e-5) continue;
			const behind = r.dot(b.up) / far;
			if (behind <= 0) continue;
			move = Math.max(move, b.high * Math.exp(-((a / b.long) ** 2)) * Math.pow(behind, 1.5));
		}
		if (move) for (let k = 0; k < 3; k++) position[i * 3 + k] += model.normal[i * 3 + k] * move;
	}
	// The way the skin faces at each point: of all the triangles that meet
	// there, wherever the model has the point twice (at a seam of its skin).
	const key = (i) => Math.round(model.position[i * 3] * 2e5) + ':' + Math.round(model.position[i * 3 + 1] * 2e5) + ':' + Math.round(model.position[i * 3 + 2] * 2e5);
	const facing = new Map();
	const a = new THREE.Vector3(), b = new THREE.Vector3(), c = new THREE.Vector3();
	for (let t = 0; t < model.index.length; t += 3) {
		const [i, j, k] = [model.index[t], model.index[t + 1], model.index[t + 2]];
		a.fromArray(position, i * 3); b.fromArray(position, j * 3); c.fromArray(position, k * 3);
		b.sub(a); c.sub(a); b.cross(c);
		for (const n of [i, j, k]) {
			const name = key(n);
			if (!facing.has(name)) facing.set(name, new THREE.Vector3());
			facing.get(name).add(b);
		}
	}
	const normal = new Float32Array(count * 3);
	for (let i = 0; i < count; i++) facing.get(key(i)).clone().normalize().toArray(normal, i * 3);
	return { ...model, position, normal };
}

// build makes the hand of the model's parts: its mesh, the edge round it,
// and its joints, each where it is at rest.
function build(model) {
	// Twice finer: sixteen triangles for each of the model's.
	model = knuckled(smooth(smooth(model)));
	const geometry = new THREE.BufferGeometry();
	geometry.setAttribute('position', new THREE.BufferAttribute(model.position, 3));
	geometry.setAttribute('normal', new THREE.BufferAttribute(model.normal, 3));
	geometry.setAttribute('skinIndex', new THREE.Uint16BufferAttribute(Array.from(model.joints), 4));
	geometry.setAttribute('skinWeight', new THREE.BufferAttribute(model.weights, 4));
	geometry.setIndex(new THREE.BufferAttribute(model.index, 1));
	const bones = model.bones.map((n) => {
		const bone = new THREE.Bone();
		bone.name = n.name;
		bone.position.fromArray(n.translation || [0, 0, 0]);
		bone.quaternion.fromArray(n.rotation || [0, 0, 0, 1]);
		return bone;
	});
	const skeleton = new THREE.Skeleton(bones, bones.map((_, i) => new THREE.Matrix4().fromArray(model.inverse, i * 16)));
	const root = new THREE.Group();
	for (const bone of bones) root.add(bone);
	// Drawn as which way its skin faces: what the picture is made from.
	const mesh = new THREE.SkinnedMesh(geometry, new THREE.MeshNormalMaterial());
	mesh.frustumCulled = false;
	root.add(mesh);
	mesh.bind(skeleton, new THREE.Matrix4());
	root.matrixAutoUpdate = false;
	const rest = Object.fromEntries(bones.map((b) => [b.name, { bone: b, at: b.position.clone(), turned: b.quaternion.clone() }]));
	mark(model, rest);
	// For the picture of what is marked, the hand itself only hides what is
	// behind it.
	const hides = new THREE.MeshBasicMaterial({ colorWrite: false, polygonOffset: true, polygonOffsetFactor: 1, polygonOffsetUnits: 2 });
	return { root, rest, mesh, faces: mesh.material, hides };
}

// mark draws on the hand what a drawing of a hand has and the model's shape
// alone does not show: the wrinkles on the back of each finger's joints, and
// its nail. Each is a thin thread on the skin, where the skin is at rest, held
// by the joint it lies on, so that it goes with the hand as it bends. They
// are drawn apart from the hand (layer 1), for the sketch to draw as lines.
function mark(model, rest) {
	const thread = new THREE.MeshBasicMaterial({ color: 0xffffff });
	// How far the skin is from a point inside the hand, in a direction: where
	// a line from the point first goes through one of the model's triangles.
	const corners = model.position, triangles = model.index, middles = new Float32Array(triangles.length);
	for (let t = 0; t < triangles.length; t += 3) {
		for (let k = 0; k < 3; k++) middles[t + k] = (corners[triangles[t] * 3 + k] + corners[triangles[t + 1] * 3 + k] + corners[triangles[t + 2] * 3 + k]) / 3;
	}
	const a = new THREE.Vector3(), b = new THREE.Vector3(), c = new THREE.Vector3(), hit = new THREE.Vector3();
	const skin = (from, toward) => {
		const ray = new THREE.Ray(from, toward);
		let near = Infinity;
		for (let t = 0; t < triangles.length; t += 3) {
			// Only the triangles near the line.
			const x = middles[t] - from.x, y = middles[t + 1] - from.y, z = middles[t + 2] - from.z;
			const along = x * toward.x + y * toward.y + z * toward.z;
			if (along < -0.003 || along > 0.04 || x * x + y * y + z * z - along * along > 1.6e-5) continue;
			a.fromArray(corners, triangles[t] * 3); b.fromArray(corners, triangles[t + 1] * 3); c.fromArray(corners, triangles[t + 2] * 3);
			if (ray.intersectTriangle(a, b, c, false, hit)) near = Math.min(near, hit.distanceTo(from));
		}
		return near < Infinity ? near : 0.0075;
	};
	const on = (from, toward) => from.clone().addScaledVector(toward, skin(from, toward) + 0.00035);
	const lay = (joint, points, closed) => {
		const r = rest[joint], back = new THREE.Matrix4().compose(r.at, r.turned, new THREE.Vector3(1, 1, 1)).invert();
		const curve = new THREE.CatmullRomCurve3(points.map((p) => p.clone().applyMatrix4(back)), !!closed);
		const line = new THREE.Mesh(new THREE.TubeGeometry(curve, points.length * 4, 0.00027, 5, !!closed), thread);
		line.layers.set(1);
		// After the hand, which hides what of them is behind it: a thing
		// hides only what is drawn after it.
		line.renderOrder = 1;
		line.frustumCulled = false;
		r.bone.add(line);
	};
	// The back of a finger at a joint is the joint's own up, as WebXR gives
	// a hand's joints: the thumb's is turned from the fingers'.
	const frame = (a, b) => {
		const along = rest[b].at.clone().sub(rest[a].at), length = along.length();
		along.normalize();
		const up = new THREE.Vector3(0, 1, 0).applyQuaternion(rest[a].turned);
		const out = up.addScaledVector(along, -up.dot(along)).normalize();
		return { along, length, out, across: along.clone().cross(out) };
	};
	// A wrinkle across the back of a finger at a joint: short, and a little
	// bowed toward the finger's end.
	const wrinkle = (held, joint, f, off, wide) => {
		const points = [];
		for (let k = -3; k <= 3; k++) {
			const a = k / 3 * wide * deg, toward = f.out.clone().multiplyScalar(Math.cos(a)).addScaledVector(f.across, Math.sin(a));
			points.push(on(rest[joint].at.clone().addScaledVector(f.along, off + 0.0007 * (1 - (k / 3) ** 2)), toward));
		}
		lay(held, points);
	};
	// The nail, on the back of a finger's end: from a little past the joint
	// to just short of the finger's tip, and nearly as wide as the finger's
	// back; round at its root and at its end, straight at its sides.
	const nail = (last, f) => {
		const tip = skin(rest[last].at, f.along), points = [];
		for (let k = 0; k < 20; k++) {
			const t = k / 20 * 2 * Math.PI, square = (x) => Math.sign(x) * Math.pow(Math.abs(x), 0.55);
			const a = 0.98 * square(Math.sin(t));
			const toward = f.out.clone().multiplyScalar(Math.cos(a)).addScaledVector(f.across, Math.sin(a));
			points.push(on(rest[last].at.clone().addScaledVector(f.along, tip * (0.66 + 0.26 * square(Math.cos(t)))), toward));
		}
		lay(last, points, true);
	};
	for (const names of Object.values(fingers)) {
		const [, knuckle, middle, last, end] = names;
		const second = frame(middle, last), third = frame(last, end);
		// The finger's two joints: a few wrinkles on the back of each, of
		// their own lengths, the ones in the middle the longest.
		[[-0.0029, 22], [-0.001, 36], [0.0009, 38], [0.0028, 25]].forEach(([off, wide]) => wrinkle(knuckle, middle, second, off, wide));
		[[-0.0011, 24], [0.0009, 30]].forEach(([off, wide]) => wrinkle(middle, last, third, off, wide));
		nail(last, third);
	}
	// The thumb has one joint fewer: the wrinkles of its two, and its nail.
	const [, low, high, end] = thumb;
	const lower = frame(low, high), upper = frame(high, end);
	[[-0.002, 24], [0, 34], [0.002, 26]].forEach(([off, wide]) => wrinkle(thumb[0], low, lower, off, wide));
	[[-0.0026, 24], [-0.0008, 38], [0.0011, 38], [0.003, 26]].forEach(([off, wide]) => wrinkle(low, high, upper, off, wide));
	nail(high, upper);
}

// bend bends a finger at its joints, from the palm out, each by its angle
// toward toward: every joint beyond one that bends goes with it.
function bend(rest, names, angles, toward) {
	const turn = new THREE.Quaternion();
	let before = null, at = null;
	names.forEach((name, i) => {
		const r = rest[name];
		at = before ? at.clone().add(r.at.clone().sub(before.at).applyQuaternion(turn)) : r.at.clone();
		const next = rest[names[i + 1]];
		if (next && angles[i]) {
			// Round the line across the finger: its bone, turned as far as it
			// is by now, crossed with where it bends toward.
			const along = next.at.clone().sub(r.at).applyQuaternion(turn).normalize();
			const across = toward.clone().applyQuaternion(turn).cross(along).normalize();
			turn.premultiply(new THREE.Quaternion().setFromAxisAngle(across, -angles[i] * deg));
		}
		r.bone.position.copy(at);
		r.bone.quaternion.copy(turn).multiply(r.turned);
		before = r;
	});
}

const mix = (a, b, m) => a + (b - a) * m;

// hold puts the hand in its pose: pointing, and giving as it touches (down,
// from 0 to 1).
function hold(hand, down) {
	// The model's own directions: its fingers point down its y, the back of
	// the hand is up its x, and the thumb is off toward its -z.
	const palm = new THREE.Vector3(-1, 0, 0);
	for (const [finger, names] of Object.entries(fingers)) {
		const angles = held[finger].map((a, i) => mix(a, (touching[finger] || held[finger])[i], down));
		bend(hand.rest, names, angles, palm);
	}
	// The thumb comes in along the forefinger, and a little under the hand.
	bend(hand.rest, thumb, held.thumb, new THREE.Vector3(-0.6, -0.5, 0.6).normalize());
}

// The model's directions to the picture's: fingers up, the back of the hand
// to the viewer, the thumb to the left, as a right hand over a screen is
// seen.
const upright = new THREE.Matrix4().set(0, 0, 1, 0, 0, -1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1);

let ready = null;
function prepare() {
	if (!ready) {
		ready = fetch('hand.glb').then((r) => {
			if (!r.ok) throw new Error('the hand: ' + r.status);
			return r.arrayBuffer();
		}).then((buffer) => {
			const hand = build(read(buffer));
			const scene = new THREE.Scene();
			scene.add(hand.root);
			// The sheet the hand's picture is made on: the whole picture.
			const paper = new THREE.ShaderMaterial({
				vertexShader: sketch.vertex, fragmentShader: sketch.fragment,
				uniforms: {
					faces: { value: null }, depths: { value: null }, marks: { value: null }, pixel: { value: new THREE.Vector2(1, 1) }, fine: { value: 1 },
					tip: { value: new THREE.Vector2() }, wrist: { value: new THREE.Vector2() },
					pencil: { value: new THREE.Vector3(...look.pencil) }, white: { value: new THREE.Vector3(...look.white) }, light: { value: new THREE.Vector3(...look.light) },
					...Object.fromEntries(Object.entries(style).map(([name, value]) => [name, { value }])),
				},
				depthTest: false, depthWrite: false, blending: THREE.NoBlending,
			});
			const sheet = new THREE.Scene();
			sheet.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), paper));
			return { hand, scene, paper, sheet, flat: new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1) };
		});
	}
	return ready;
}

// A canvas for the hand of each device's surface (a phone's, a tablet's, a
// folding phone's), over everything the stage shows in host: a hand reaches
// past its device, and is nearer than what stands beside it. Each surface
// has its own, so that one whose device nobody touches hides only its own.
const drawn = new WeakMap();
function canvasOf(surface, host) {
	let d = drawn.get(surface);
	if (!d) {
		const canvas = document.createElement('canvas');
		canvas.className = 'hand-model';
		host.appendChild(canvas);
		const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: false, preserveDrawingBuffer: true });
		renderer.setClearColor(0x000000, 0);
		// What the hand is made of at each point, which its picture is made from.
		const made = new THREE.WebGLRenderTarget(1, 1, { depthTexture: new THREE.DepthTexture(1, 1) });
		// And what is marked on it, where the hand does not hide it.
		const marked = new THREE.WebGLRenderTarget(1, 1);
		drawn.set(surface, d = { canvas, renderer, made, marked, key: '' });
	}
	return d;
}

const angle = (style, name) => parseFloat(style.getPropertyValue(name)) || 0;

const api = {
	// draw shows the hand on a phone: surface is the phone's surface, body
	// the phone that is touched, mark an element that stands where the
	// finger's tip is, on the phone's screen, and how the hand shows: shows
	// (0 to 1, as it comes and goes) and down (0 to 1, as it touches).
	draw(made, surface, body, mark, how) {
		const host = surface.parentElement, d = canvasOf(surface, host), canvas = d.canvas;
		// Where the phone and the finger's tip are in the picture, as the
		// camera shows them.
		const sr = host.getBoundingClientRect(), br = body.getBoundingClientRect(), mr = mark.getBoundingClientRect();
		const k = host.offsetWidth / sr.width || 1;
		const phone = { x: (br.left - sr.left) * k, y: (br.top - sr.top) * k, w: br.width * k, h: br.height * k };
		// How large a hand is beside it: what it reaches, in the picture's
		// pixels, is as long as a phone upright is, 15 cm, whatever device it
		// works (its long side is data-long metres long).
		// Its length is the side its data-span says (a folding phone's hinge,
		// which an unfolded wide one is narrower along than across), as the
		// camera shows it, or else its longest side.
		const span = parseFloat(body.dataset.span) * br.width / (body.offsetWidth || br.width) * k || Math.max(phone.w, phone.h);
		const reach = span * 0.15 / (parseFloat(body.dataset.long) || 0.15);
		const style = getComputedStyle(body);
		const turn = angle(style, '--rest') + angle(style, '--turn'), tilt = style.getPropertyValue('--tilt') ? angle(style, '--tilt') : 3;
		// The hand is at the phone's screen: as a move turns the screen away
		// from the camera it fades, and is gone well before the screen is edge
		// on.
		const facing = Math.max(0, Math.min(1, (Math.cos(turn * deg) * Math.cos(tilt * deg) - 0.35) / 0.3));
		if (facing <= 0) {
			canvas.hidden = true;
			d.key = '';
			return;
		}
		// It goes with its phone: as the phone fades, it does, and while an
		// animation has the phone clipped (an iris, a wipe), it is not seen.
		const clip = surface.style.clipPath;
		if (clip && clip !== 'none') {
			canvas.hidden = true;
			d.key = '';
			return;
		}
		const faded = parseFloat(surface.style.opacity || '1');
		how = { ...how, shows: how.shows * facing * (Number.isFinite(faded) ? faded : 1) };
		// Where its finger's tip is. As the hand comes it is off to the lower
		// right, where the arm it is on comes from.
		const away = 1 - how.shows;
		const point = { x: (mr.left - sr.left) * k + away * reach * 0.4, y: (mr.top - sr.top) * k + away * reach * 0.55 };
		// The canvas is where the hand is: from a little up and left of its
		// finger's tip to as far down and right as a hand and its wrist reach.
		const box = { x: point.x - reach * 0.45, y: point.y - reach * 0.45, w: reach * 1.75, h: reach * 2 };
		const tip = { x: point.x - box.x, y: point.y - box.y };
		const key = [box.x, box.y, box.w, box.h, tip.x, tip.y, turn, tilt, how.shows, how.down].map((n) => n.toFixed(2)).join(' ');
		canvas.hidden = false;
		if (key === d.key) return;
		d.key = key;
		// No more pixels than a large picture needs.
		const ratio = Math.min(devicePixelRatio || 1, Math.sqrt(7e6 / (box.w * box.h)));
		d.renderer.setPixelRatio(ratio);
		d.renderer.setSize(box.w, box.h, false);
		// Twice as fine as the picture, where that is not too much: its edge
		// is smooth then.
		const twice = Math.min(2, Math.sqrt(16e6 / (box.w * box.h * ratio * ratio)));
		d.made.setSize(Math.round(box.w * ratio * twice), Math.round(box.h * ratio * twice));
		d.marked.setSize(d.made.width, d.made.height);
		// A ghost throws next to no shade: a breath of it on the glass, nearer
		// as it touches.
		const off = reach * (0.01 + 0.024 * (1 - how.down));
		canvas.style.cssText = 'left:' + box.x.toFixed(2) + 'px;top:' + box.y.toFixed(2) + 'px;width:' + box.w.toFixed(2) + 'px;height:' + box.h.toFixed(2) + 'px;opacity:' + how.shows.toFixed(3) +
			';filter:drop-shadow(' + (off * 0.6).toFixed(2) + 'px ' + off.toFixed(2) + 'px ' + off.toFixed(2) + 'px rgba(0,0,0,0.14))';
		// The picture's pixels are the camera's units, from its lower left. It
		// sees as deep as a hand reaches, so that how far each part is tells.
		const deep = reach * 1.6;
		const camera = new THREE.OrthographicCamera(0, box.w, box.h, 0, 0, 2 * deep);
		camera.position.z = deep;
		const { hand, scene, paper, sheet, flat } = made;
		hold(hand, how.down);
		// A phone is about 15 cm tall, as long as reach: the hand is as large
		// beside it as a hand is, held a little off the glass until it touches. It is the
		// other hand of someone who holds the phone: it comes up from the
		// lower right, its finger slanting up and to the left, its wrist well
		// off the glass, and is seen from above, as they see it.
		const size = reach / 0.15 * mix(1.0, 0.975, how.down);
		const lifted = new THREE.Matrix4().makeRotationX(mix(-33, -27, how.down) * deg).multiply(upright);
		// It is seen as its owner sees it, who looks straight at the phone
		// they hold, with their right hand coming in from their right: a
		// little from its inner side, so that the finger shows its length
		// before the rest of the hand. The phone stands turned on the stage,
		// and the hand goes with it only a little.
		const held = new THREE.Matrix4().makeRotationX(-tilt * 0.3 * deg).multiply(new THREE.Matrix4().makeRotationY((15 + turn * 0.25) * deg));
		const tipBone = hand.rest['index-finger-tip'].bone, knuckle = hand.rest['index-finger-phalanx-proximal'].bone;
		// How far its finger slants from upright in the picture, when the hand
		// is turned by so much on the glass.
		const place = (by) => {
			hand.root.matrix.copy(held).multiply(new THREE.Matrix4().makeRotationZ(by * deg)).multiply(lifted).scale(new THREE.Vector3(size, size, size));
			hand.root.updateMatrixWorld(true);
			const a = tipBone.getWorldPosition(new THREE.Vector3()), b = knuckle.getWorldPosition(new THREE.Vector3());
			return Math.atan2(b.x - a.x, b.y - a.y) / deg;
		};
		// A hand that is off the glass leans as it turns with the phone: it is
		// turned on the glass by as much as has its finger slant as its owner
		// sees it, whichever way the phone stands.
		// (Measured from straight up, round by the right: its knuckle is down
		// and to the right of its tip.)
		const slant = 145;
		let low = -40, high = 110;
		for (let i = 0; i < 14; i++) {
			const mid = (low + high) / 2, d = ((place(mid) - slant + 540) % 360) - 180;
			if (d > 0) low = mid; else high = mid;
		}
		place((low + high) / 2);
		// The pad of its forefinger where the run touched. The model's tip
		// joint is in the middle of the finger's last part, 11 mm from its
		// end; a finger touches glass some 7 mm from its end, so the touch is
		// that much further out along the finger than the joint (REACH, in
		// lengths from the last knuckle to the joint).
		const at = tipBone.getWorldPosition(new THREE.Vector3());
		at.add(at.clone().sub(hand.rest['index-finger-phalanx-distal'].bone.getWorldPosition(new THREE.Vector3())).multiplyScalar(REACH));
		hand.root.matrix.premultiply(new THREE.Matrix4().makeTranslation(tip.x - at.x, box.h - tip.y - at.y, -at.z));
		hand.root.updateMatrixWorld(true);
		// What it is made of, and then what is marked on it, where the hand
		// itself does not hide that.
		const wrist = hand.rest.wrist.bone.getWorldPosition(new THREE.Vector3());
		d.renderer.setRenderTarget(d.made);
		d.renderer.clear();
		d.renderer.render(scene, camera);
		camera.layers.enable(1);
		hand.mesh.material = hand.hides;
		d.renderer.setRenderTarget(d.marked);
		d.renderer.clear();
		d.renderer.render(scene, camera);
		hand.mesh.material = hand.faces;
		d.renderer.setRenderTarget(null);
		paper.uniforms.faces.value = d.made.texture;
		paper.uniforms.depths.value = d.made.depthTexture;
		paper.uniforms.marks.value = d.marked.texture;
		paper.uniforms.pixel.value.set(1 / d.made.width, 1 / d.made.height);
		// As fine as the picture is: a line is as wide on a large video.
		paper.uniforms.fine.value = ratio * twice * Math.max(1, reach / 520);
		// Where the finger's tip and the wrist are in the picture: between
		// them it is whole, and past the wrist it is gone.
		paper.uniforms.tip.value.set(tip.x / box.w, 1 - tip.y / box.h);
		paper.uniforms.wrist.value.set(wrist.x / box.w, wrist.y / box.h);
		d.renderer.clear();
		d.renderer.render(sheet, flat);
		S.touch();
	},
	// hide takes the hand off a phone's surface.
	hide(surface) {
		const d = drawn.get(surface);
		if (d && !d.canvas.hidden) { d.canvas.hidden = true; d.key = ''; S.touch(); }
	},
};

// The stage waits for the hand before its first picture; where the hand
// cannot be made (no model, no WebGL), the phone's scene draws its own.
prepare().then((made) => window.axxHandIs({ ...api, made }), (err) => {
	// Why not, for whoever asks (a test, a person at the console).
	S.handProblem = String(err && err.stack || err);
	console.warn('axx: ' + err.message);
	window.axxHandIs(null);
});
