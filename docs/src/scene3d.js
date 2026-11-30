// Fonte legível dos artefatos 3D PBR do DriveSync (Three.js).
// Bundle de produção em docs/assets/scene3d.js gerado com:
//   esbuild docs/src/scene3d.js --bundle --format=esm --minify --target=es2020 --outfile=docs/assets/scene3d.js

import * as THREE from 'three';
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js';
import { RoomEnvironment } from 'three/examples/jsm/environments/RoomEnvironment.js';

function createSoftShadowTexture(darkTheme = false) {
  const size = 256;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');
  const grad = ctx.createRadialGradient(size / 2, size / 2, size * 0.06, size / 2, size / 2, size * 0.48);
  if (darkTheme) {
    grad.addColorStop(0, 'rgba(0, 0, 0, 0.72)');
    grad.addColorStop(0.55, 'rgba(0, 0, 0, 0.28)');
    grad.addColorStop(1, 'rgba(0, 0, 0, 0)');
  } else {
    grad.addColorStop(0, 'rgba(17, 19, 24, 0.26)');
    grad.addColorStop(0.52, 'rgba(17, 19, 24, 0.09)');
    grad.addColorStop(1, 'rgba(17, 19, 24, 0)');
  }
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, size, size);
  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

function createBrushedMetalBumpTexture() {
  const w = 256;
  const h = 256;
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#808080';
  ctx.fillRect(0, 0, w, h);
  for (let y = 0; y < h; y += 1) {
    const v = 118 + Math.floor(Math.sin(y * 1.9) * 7 + ((y * 37) % 15));
    ctx.fillStyle = `rgb(${v},${v},${v})`;
    ctx.fillRect(0, y, w, 1);
  }
  const tex = new THREE.CanvasTexture(canvas);
  tex.wrapS = THREE.RepeatWrapping;
  tex.wrapT = THREE.RepeatWrapping;
  tex.repeat.set(2, 2);
  return tex;
}

/**
 * Industrial silkscreen engraving texture for the top milled-aluminum plate
 * (Braun / Teenage Engineering hardware precision aesthetic)
 */
function createTopPlateSilkscreenTexture() {
  const w = 1024;
  const h = 768;
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d');

  // Subtle brushed anodized aluminum base
  ctx.fillStyle = '#e4e8ef';
  ctx.fillRect(0, 0, w, h);
  for (let y = 0; y < h; y += 2) {
    ctx.fillStyle = y % 4 === 0 ? 'rgba(255,255,255,0.22)' : 'rgba(17,19,24,0.018)';
    ctx.fillRect(0, y, w, 1);
  }

  // Fine architectural hairline border inset
  ctx.strokeStyle = 'rgba(17, 19, 24, 0.28)';
  ctx.lineWidth = 3;
  ctx.strokeRect(42, 42, w - 84, h - 84);

  // Subtle calibration tick marks along front edge
  ctx.fillStyle = 'rgba(17, 19, 24, 0.48)';
  for (let i = 0; i <= 24; i += 1) {
    const x = 180 + i * 28;
    const tickH = i % 6 === 0 ? 20 : 11;
    ctx.fillRect(x, h - 82, 3, tickH);
  }

  // Crisp laser-etched hardware typography
  ctx.fillStyle = '#0f1117';
  ctx.font = '700 30px monospace';
  ctx.fillText('DRIVESYNC CORE', 72, h - 98);

  ctx.textAlign = 'right';
  ctx.fillStyle = '#1d4ed8';
  ctx.fillText('GO ENGINE // 15 MiB', w - 72, h - 98);

  // Channel markings behind the 3 magnetic pucks
  ctx.textAlign = 'center';
  ctx.fillStyle = '#1f2430';
  ctx.font = '700 24px monospace';
  ctx.fillText('01 DRIVE', w * 0.255, 186);
  ctx.fillText('02 MULTI', w * 0.5, 186);
  ctx.fillText('03 LAN/S3', w * 0.745, 186);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

function detectSoftwareWebGL(renderer) {
  try {
    const gl = renderer.getContext();
    const dbg = gl.getExtension('WEBGL_debug_renderer_info');
    if (!dbg) return false;
    const info = String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) || '');
    return /swiftshader|llvmpipe|softpipe|software|mesa offscreen/i.test(info);
  } catch {
    return false;
  }
}

function isReducedMotion() {
  return window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/**
 * Hero 3D Artifact — DriveSync Core (Industrial Milled Aluminum + Graphite + Optical Glass)
 * Interactive 360-degree drag with spring inertia, exploded layers, and live mode articulation.
 */
export function createHeroCoreScene(container, callbacks = {}) {
  if (!container) return null;

  let renderer;
  try {
    renderer = new THREE.WebGLRenderer({
      antialias: true,
      alpha: true,
      preserveDrawingBuffer: true,
      powerPreference: 'high-performance',
    });
  } catch {
    return null;
  }

  const isSoftware = detectSoftwareWebGL(renderer);
  renderer.setPixelRatio(isSoftware ? 1 : Math.min(window.devicePixelRatio || 1, 2));
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.1;
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.domElement.className = 'scene3d-canvas';
  renderer.domElement.setAttribute('aria-hidden', 'true');
  container.appendChild(renderer.domElement);

  const scene = new THREE.Scene();

  // Telephoto studio product lens (34° FOV, crisp geometry with zero fisheye)
  const camera = new THREE.PerspectiveCamera(34, 1, 0.1, 45);
  camera.position.set(0, 2.25, 5.55);
  camera.lookAt(0, 0.04, 0);

  // Procedural Studio IBL (zero external HDR download, cleanly disposed after bake)
  const pmrem = new THREE.PMREMGenerator(renderer);
  const roomEnv = new RoomEnvironment();
  const envTex = pmrem.fromScene(roomEnv, 0.04).texture;
  scene.environment = envTex;
  roomEnv.dispose();
  pmrem.dispose();

  // Precision 3-point studio lighting
  const keyLight = new THREE.DirectionalLight(0xffffff, 2.1);
  keyLight.position.set(4.5, 6.8, 5.2);
  scene.add(keyLight);

  const rimLight = new THREE.DirectionalLight(0xdbeafe, 1.45);
  rimLight.position.set(-5.0, 3.4, -4.5);
  scene.add(rimLight);

  const fillLight = new THREE.DirectionalLight(0xeef2f7, 0.85);
  fillLight.position.set(0, -4.0, 3.2);
  scene.add(fillLight);

  const brushedBump = createBrushedMetalBumpTexture();

  // Shared PBR Materials
  const matAlumLight = new THREE.MeshPhysicalMaterial({
    color: 0xe4e8ef,
    metalness: 0.82,
    roughness: 0.24,
    bumpMap: brushedBump,
    bumpScale: 0.004,
    clearcoat: 0.36,
    clearcoatRoughness: 0.22,
    envMapIntensity: 1.25,
  });

  const matAlumMid = new THREE.MeshPhysicalMaterial({
    color: 0xc8cfd9,
    metalness: 0.88,
    roughness: 0.22,
    bumpMap: brushedBump,
    bumpScale: 0.005,
    clearcoat: 0.3,
    envMapIntensity: 1.32,
  });

  const matSteelPin = new THREE.MeshPhysicalMaterial({
    color: 0xedf1f7,
    metalness: 0.96,
    roughness: 0.12,
    envMapIntensity: 1.55,
  });

  const matGraphite = new THREE.MeshPhysicalMaterial({
    color: 0x191d25,
    metalness: 0.68,
    roughness: 0.3,
    clearcoat: 0.55,
    clearcoatRoughness: 0.16,
    envMapIntensity: 1.4,
  });

  const matDarkTrim = new THREE.MeshStandardMaterial({
    color: 0x11141a,
    metalness: 0.45,
    roughness: 0.5,
  });

  const matOpticalGlass = new THREE.MeshPhysicalMaterial({
    color: 0xdbeafe,
    metalness: 0.08,
    roughness: 0.05,
    transparent: true,
    opacity: 0.34,
    clearcoat: 1.0,
    clearcoatRoughness: 0.04,
    reflectivity: 1.0,
    envMapIntensity: 1.9,
    depthWrite: false,
  });

  const matCobaltCore = new THREE.MeshPhysicalMaterial({
    color: 0x1d4ed8,
    emissive: 0x1d4ed8,
    emissiveIntensity: 0.68,
    metalness: 0.35,
    roughness: 0.16,
    clearcoat: 0.9,
  });

  const matEmerald = new THREE.MeshPhysicalMaterial({
    color: 0x10b981,
    emissive: 0x059669,
    emissiveIntensity: 0.78,
    metalness: 0.25,
    roughness: 0.18,
    clearcoat: 0.85,
  });

  const matAmber = new THREE.MeshPhysicalMaterial({
    color: 0xf59e0b,
    emissive: 0xd97706,
    emissiveIntensity: 0.62,
    metalness: 0.25,
    roughness: 0.2,
  });

  // Root Assembly
  const root = new THREE.Group();
  scene.add(root);

  // Soft studio contact shadow plane (scales subtly with explosion height)
  const shadowGeo = new THREE.PlaneGeometry(4.9, 4.9);
  const shadowMat = new THREE.MeshBasicMaterial({
    map: createSoftShadowTexture(false),
    transparent: true,
    depthWrite: false,
  });
  const shadowPlane = new THREE.Mesh(shadowGeo, shadowMat);
  shadowPlane.rotation.x = -Math.PI / 2;
  shadowPlane.position.y = -1.16;
  scene.add(shadowPlane);

  // 4 Vertical Steel Precision Guide Rods
  const guideRods = new THREE.Group();
  const rodGeo = new THREE.CylinderGeometry(0.032, 0.032, 1.55, 16);
  const rodCoords = [
    [-1.12, -0.82],
    [1.12, -0.82],
    [-1.12, 0.82],
    [1.12, 0.82],
  ];
  rodCoords.forEach(([x, z]) => {
    const rod = new THREE.Mesh(rodGeo, matSteelPin);
    rod.position.set(x, 0.02, z);
    guideRods.add(rod);
  });
  root.add(guideRods);

  // =========================================================================
  // LAYER 1 (BOTTOM): Cache L1 RAM / LRU + 16 Physical Block Cells
  // =========================================================================
  const bottomGroup = new THREE.Group();
  root.add(bottomGroup);

  const baseChassis = new THREE.Mesh(new RoundedBoxGeometry(2.76, 0.3, 2.08, 5, 0.075), matAlumMid);
  bottomGroup.add(baseChassis);

  const trayMesh = new THREE.Mesh(new RoundedBoxGeometry(2.1, 0.08, 1.44, 3, 0.025), matDarkTrim);
  trayMesh.position.y = 0.14;
  bottomGroup.add(trayMesh);

  const footGeo = new THREE.CylinderGeometry(0.11, 0.12, 0.06, 20);
  [
    [-1.08, -0.76],
    [1.08, -0.76],
    [-1.08, 0.76],
    [1.08, 0.76],
  ].forEach(([x, z]) => {
    const foot = new THREE.Mesh(footGeo, matDarkTrim);
    foot.position.set(x, -0.17, z);
    bottomGroup.add(foot);
  });

  // 16 Interactive 3D Block Cells inside the bottom storage module
  const cellGeo = new RoundedBoxGeometry(0.38, 0.11, 0.24, 2, 0.022);
  const blockCells = [];
  for (let row = 0; row < 4; row += 1) {
    for (let col = 0; col < 4; col += 1) {
      const cellMat = new THREE.MeshStandardMaterial({
        color: 0x262c38,
        emissive: 0x000000,
        emissiveIntensity: 0,
        metalness: 0.45,
        roughness: 0.28,
      });
      const cell = new THREE.Mesh(cellGeo, cellMat);
      const cx = (col - 1.5) * 0.47;
      const cz = (row - 1.5) * 0.31;
      cell.position.set(cx, 0.2, cz);
      bottomGroup.add(cell);
      blockCells.push({
        mesh: cell,
        mat: cellMat,
        baseY: 0.2,
        targetY: 0.2,
        phase: row * 4 + col,
      });
    }
  }

  // =========================================================================
  // LAYER 2 (MIDDLE): drivesyncd Go Engine Monolith (~15 MiB)
  // =========================================================================
  const midGroup = new THREE.Group();
  root.add(midGroup);

  const coreBody = new THREE.Mesh(new RoundedBoxGeometry(2.64, 0.42, 1.96, 5, 0.075), matGraphite);
  midGroup.add(coreBody);

  // Machined cooling fins along left & right edges
  const finGeo = new RoundedBoxGeometry(0.08, 0.26, 0.08, 2, 0.015);
  for (let i = 0; i < 7; i += 1) {
    const fz = (i - 3) * 0.22;
    const finL = new THREE.Mesh(finGeo, matAlumMid);
    finL.position.set(-1.33, 0, fz);
    midGroup.add(finL);

    const finR = new THREE.Mesh(finGeo, matAlumMid);
    finR.position.set(1.33, 0, fz);
    midGroup.add(finR);
  }

  // Optical recessed core window on top of engine
  const coreRecess = new THREE.Mesh(new RoundedBoxGeometry(1.56, 0.08, 1.06, 3, 0.03), matDarkTrim);
  coreRecess.position.y = 0.19;
  midGroup.add(coreRecess);

  const opticalRing = new THREE.Mesh(new THREE.TorusGeometry(0.36, 0.044, 18, 56), matCobaltCore);
  opticalRing.rotation.x = Math.PI / 2;
  opticalRing.position.y = 0.245;
  midGroup.add(opticalRing);

  const innerRotor = new THREE.Mesh(new THREE.CylinderGeometry(0.18, 0.18, 0.09, 6), matSteelPin);
  innerRotor.position.y = 0.245;
  midGroup.add(innerRotor);

  const glassCover = new THREE.Mesh(new RoundedBoxGeometry(1.66, 0.06, 1.16, 4, 0.02), matOpticalGlass);
  glassCover.position.y = 0.285;
  midGroup.add(glassCover);

  // 3 Front Telemetry Status LEDs
  const ledGeo = new THREE.CapsuleGeometry(0.028, 0.08, 6, 10);
  const led1 = new THREE.Mesh(ledGeo, matEmerald);
  led1.rotation.z = Math.PI / 2;
  led1.position.set(-0.88, 0.0, 0.99);
  midGroup.add(led1);

  const led2 = new THREE.Mesh(ledGeo, matCobaltCore);
  led2.rotation.z = Math.PI / 2;
  led2.position.set(-0.62, 0.0, 0.99);
  midGroup.add(led2);

  const led3 = new THREE.Mesh(ledGeo, matAmber);
  led3.rotation.z = Math.PI / 2;
  led3.position.set(-0.36, 0.0, 0.99);
  midGroup.add(led3);

  // Machined front port slots
  const portGeo = new RoundedBoxGeometry(0.22, 0.075, 0.04, 2, 0.015);
  [0.42, 0.72, 1.0].forEach((px) => {
    const port = new THREE.Mesh(portGeo, matDarkTrim);
    port.position.set(px, -0.02, 0.975);
    midGroup.add(port);
  });

  // =========================================================================
  // LAYER 3 (TOP): Multi-Cloud Cap + Silkscreen Faceplate + 3 Magnetic Pucks
  // =========================================================================
  const topGroup = new THREE.Group();
  root.add(topGroup);

  const topPlate = new THREE.Mesh(new RoundedBoxGeometry(2.68, 0.24, 2.0, 5, 0.07), matAlumLight);
  topGroup.add(topPlate);

  // Precision silkscreen engraved bead-blasted aluminum faceplate inset on top surface
  const silkFaceplate = new THREE.Mesh(
    new THREE.PlaneGeometry(2.44, 1.78),
    new THREE.MeshStandardMaterial({
      map: createTopPlateSilkscreenTexture(),
      metalness: 0.12,
      roughness: 0.52,
      envMapIntensity: 0.72,
    }),
  );
  silkFaceplate.rotation.x = -Math.PI / 2;
  silkFaceplate.position.y = 0.122;
  topGroup.add(silkFaceplate);

  // Corner anodized screw heads
  const screwGeo = new THREE.CylinderGeometry(0.055, 0.055, 0.03, 16);
  rodCoords.forEach(([x, z]) => {
    const screw = new THREE.Mesh(screwGeo, matSteelPin);
    screw.position.set(x, 0.132, z);
    topGroup.add(screw);
  });

  // 3 Modular Magnetic Pucks on top
  const puckBaseGeo = new THREE.CylinderGeometry(0.24, 0.26, 0.11, 32);
  const puckRingGeo = new THREE.TorusGeometry(0.16, 0.026, 12, 32);
  const pucks = [];
  const puckX = [-0.66, 0, 0.66];
  puckX.forEach((px, idx) => {
    const pGroup = new THREE.Group();
    const pBase = new THREE.Mesh(puckBaseGeo, matGraphite);
    const pRingMat = (idx === 0 ? matCobaltCore : idx === 1 ? matEmerald : matCobaltCore).clone();
    const pRing = new THREE.Mesh(puckRingGeo, pRingMat);
    pRing.rotation.x = Math.PI / 2;
    pRing.position.y = 0.062;
    pGroup.add(pBase, pRing);
    pGroup.position.set(px, 0.19, 0.02);
    topGroup.add(pGroup);
    pucks.push({ group: pGroup, ringMat: pRingMat, baseX: px, targetY: 0.19 });
  });

  // =========================================================================
  // PHYSICAL DATA PACKET STREAM (Vertical Optical Bus Capsules)
  // =========================================================================
  const packetCount = 12;
  const packetGeo = new THREE.CapsuleGeometry(0.026, 0.09, 6, 8);
  const packets = [];
  for (let i = 0; i < packetCount; i += 1) {
    const lane = i % 3;
    const pMat = (lane === 1 ? matCobaltCore : matEmerald).clone();
    const mesh = new THREE.Mesh(packetGeo, pMat);
    root.add(mesh);
    packets.push({
      mesh,
      mat: pMat,
      lane,
      x: puckX[lane],
      z: (lane - 1) * 0.12,
      t: i / packetCount,
      dir: i % 2 === 0 ? 1 : -1,
    });
  }

  // =========================================================================
  // INTERACTION STATE (Inertial 360° Drag + Mode Choreography)
  // =========================================================================
  let currentMode = 'sync';
  let exploded = false;
  let isDragging = false;
  let lastX = 0;
  let lastY = 0;
  let targetRotY = -0.5;
  let targetRotX = 0.12;
  let currentRotY = targetRotY;
  let currentRotX = targetRotX;
  let velY = 0;
  let velX = 0;

  // Start slightly breathing open (0.56) so guide rods & internal core hint immediately
  let curBottomY = -0.54;
  let curMidY = 0.0;
  let curTopY = 0.54;
  let curTopTiltZ = 0;

  const reduced = isReducedMotion();
  let inViewport = true;
  let pageVisible = !document.hidden;
  let rafId = null;
  let elapsed = 0;
  let lastTime = performance.now();

  const getLayerTargets = () => {
    const spread = exploded ? 0.96 : 0.52;
    return {
      bottomY: -spread,
      midY: 0,
      topY: spread,
      topTiltZ: currentMode === 'master' ? -0.055 : 0,
    };
  };

  const applyPuckModeVisuals = () => {
    if (currentMode === 'sync') {
      pucks[0].ringMat.color.setHex(0x1d4ed8);
      pucks[0].ringMat.emissive.setHex(0x1d4ed8);
      pucks[1].ringMat.color.setHex(0x10b981);
      pucks[1].ringMat.emissive.setHex(0x059669);
      pucks[2].ringMat.color.setHex(0x1d4ed8);
      pucks[2].ringMat.emissive.setHex(0x1d4ed8);
      pucks.forEach((p) => {
        p.targetY = 0.19;
      });
    } else if (currentMode === 'stream') {
      pucks[0].ringMat.color.setHex(0x38bdf8);
      pucks[0].ringMat.emissive.setHex(0x0284c7);
      pucks[1].ringMat.color.setHex(0x1d4ed8);
      pucks[1].ringMat.emissive.setHex(0x1d4ed8);
      pucks[2].ringMat.color.setHex(0x10b981);
      pucks[2].ringMat.emissive.setHex(0x059669);
      pucks[0].targetY = 0.25;
      pucks[1].targetY = 0.3;
      pucks[2].targetY = 0.25;
    } else {
      pucks[0].ringMat.color.setHex(0x10b981);
      pucks[0].ringMat.emissive.setHex(0x059669);
      pucks[1].ringMat.color.setHex(0x2563eb);
      pucks[1].ringMat.emissive.setHex(0x1d4ed8);
      pucks[2].ringMat.color.setHex(0xef4444);
      pucks[2].ringMat.emissive.setHex(0xb91c1c);
      pucks[0].targetY = 0.2;
      pucks[1].targetY = 0.2;
      pucks[2].targetY = 0.36;
    }
  };

  applyPuckModeVisuals();

  let baseCamY = 2.25;
  let baseCamZ = 5.65;
  let curCamZ = baseCamZ;

  const updateSize = () => {
    const rect = container.getBoundingClientRect();
    const w = Math.max(220, Math.floor(rect.width));
    const h = Math.max(180, Math.floor(rect.height));
    const aspect = w / h;
    camera.aspect = aspect;
    if (w < 480) {
      baseCamY = 2.32;
      baseCamZ = 6.15;
    } else {
      baseCamY = 2.25;
      baseCamZ = 5.65;
    }
    curCamZ = baseCamZ + (exploded ? 0.72 : 0);
    camera.position.set(0, baseCamY, curCamZ);
    camera.lookAt(0, 0.02, 0);
    camera.updateProjectionMatrix();
    renderer.setSize(w, h, false);
    renderSingleFrame(0.016);
  };

  const renderSingleFrame = (dt) => {
    elapsed += dt;

    if (!isDragging && !reduced) {
      targetRotY += dt * 0.16;
    }

    currentRotY += (targetRotY - currentRotY) * Math.min(1, dt * 8.5);
    currentRotX += (targetRotX - currentRotX) * Math.min(1, dt * 8.5);
    if (!isDragging) {
      targetRotY += velY;
      targetRotX = Math.max(-0.48, Math.min(0.68, targetRotX + velX));
      velY *= 0.91;
      velX *= 0.91;
    }

    root.rotation.y = currentRotY;
    root.rotation.x = currentRotX;
    root.position.y = reduced ? 0.04 : Math.sin(elapsed * 1.15) * 0.05;

    const targets = getLayerTargets();
    const lerpK = Math.min(1, dt * 6.5);
    curBottomY += (targets.bottomY - curBottomY) * lerpK;
    curMidY += (targets.midY - curMidY) * lerpK;
    curTopY += (targets.topY - curTopY) * lerpK;
    curTopTiltZ += (targets.topTiltZ - curTopTiltZ) * lerpK;

    const targetCamZ = baseCamZ + (exploded ? 0.72 : 0);
    curCamZ += (targetCamZ - curCamZ) * lerpK;
    camera.position.set(0, baseCamY, curCamZ);
    camera.lookAt(0, 0.02, 0);

    bottomGroup.position.y = curBottomY;
    midGroup.position.y = curMidY;
    topGroup.position.y = curTopY;
    topGroup.rotation.z = curTopTiltZ;

    // Ground shadow softens slightly as layers explode vertically
    const spreadRatio = (curTopY - curBottomY) / 1.92;
    shadowPlane.scale.setScalar(0.95 + spreadRatio * 0.14);
    shadowMat.opacity = 1.0 - spreadRatio * 0.22;

    const spanH = Math.max(0.75, curTopY - curBottomY + 0.18);
    guideRods.scale.y = spanH / 1.55;
    guideRods.position.y = (curTopY + curBottomY) * 0.5;

    innerRotor.rotation.y = elapsed * (currentMode === 'stream' ? 1.8 : 0.75);

    pucks.forEach((p, idx) => {
      const hoverY = p.targetY + (reduced ? 0 : Math.sin(elapsed * 1.8 + idx * 1.3) * 0.012);
      p.group.position.y += (hoverY - p.group.position.y) * lerpK;
    });

    const activeWave = Math.floor(elapsed * 2.2) % 16;
    blockCells.forEach((c) => {
      if (currentMode === 'stream') {
        const inSpan = c.phase >= activeWave && c.phase < activeWave + 4;
        const isPrefetch = c.phase === 0 || c.phase === 1;
        if (inSpan) {
          c.mat.color.setHex(0x2563eb);
          c.mat.emissive.setHex(0x1d4ed8);
          c.mat.emissiveIntensity = 0.72;
          c.targetY = c.baseY + 0.095;
        } else if (isPrefetch || c.phase < activeWave) {
          c.mat.color.setHex(0x10b981);
          c.mat.emissive.setHex(0x047857);
          c.mat.emissiveIntensity = 0.42;
          c.targetY = c.baseY + 0.04;
        } else {
          c.mat.color.setHex(0x262c38);
          c.mat.emissive.setHex(0x000000);
          c.mat.emissiveIntensity = 0;
          c.targetY = c.baseY;
        }
      } else if (currentMode === 'master') {
        const blockedCol = c.phase % 4 === 3;
        if (blockedCol) {
          c.mat.color.setHex(0x7f1d1d);
          c.mat.emissive.setHex(0x991b1b);
          c.mat.emissiveIntensity = 0.35;
          c.targetY = c.baseY;
        } else {
          c.mat.color.setHex(0x059669);
          c.mat.emissive.setHex(0x047857);
          c.mat.emissiveIntensity = 0.32;
          c.targetY = c.baseY + 0.035;
        }
      } else {
        const pulse = (c.phase + Math.floor(elapsed * 1.5)) % 5 === 0;
        c.mat.color.setHex(pulse ? 0x1d4ed8 : 0x2f3747);
        c.mat.emissive.setHex(pulse ? 0x1d4ed8 : 0x000000);
        c.mat.emissiveIntensity = pulse ? 0.55 : 0;
        c.targetY = pulse ? c.baseY + 0.05 : c.baseY;
      }
      c.mesh.position.y += (c.targetY - c.mesh.position.y) * Math.min(1, dt * 10);
    });

    const showPackets = curTopY - curBottomY > 0.9;
    const speed = currentMode === 'stream' ? 0.65 : 0.38;
    packets.forEach((p) => {
      if (!showPackets) {
        p.mesh.visible = false;
        return;
      }
      if (currentMode === 'master' && p.lane === 2) {
        p.mesh.visible = true;
        p.mat.color.setHex(0xef4444);
        p.mat.emissive.setHex(0xb91c1c);
        p.mesh.position.set(p.x, curTopY - 0.16, p.z);
        return;
      }
      p.mesh.visible = true;
      p.t = (p.t + dt * speed * p.dir + 1) % 1;
      const y = THREE.MathUtils.lerp(curBottomY + 0.24, curTopY - 0.14, p.t);
      p.mesh.position.set(p.x, y, p.z);
      if (p.lane === 1 || currentMode === 'stream') {
        p.mat.color.setHex(0x2563eb);
        p.mat.emissive.setHex(0x1d4ed8);
      } else {
        p.mat.color.setHex(0x10b981);
        p.mat.emissive.setHex(0x059669);
      }
    });

    renderer.render(scene, camera);
  };

  const minFrameMs = isSoftware ? 75 : 0;
  let lastRenderStamp = 0;

  const loop = (now) => {
    rafId = null;
    if (!inViewport || !pageVisible) return;
    if (minFrameMs > 0 && !isDragging && now - lastRenderStamp < minFrameMs) {
      rafId = requestAnimationFrame(loop);
      return;
    }
    lastRenderStamp = now;
    const dt = Math.min(0.05, Math.max(0.001, (now - lastTime) / 1000));
    lastTime = now;
    renderSingleFrame(dt);
    if (!reduced || isDragging || Math.abs(velY) > 0.0005 || Math.abs(velX) > 0.0005) {
      rafId = requestAnimationFrame(loop);
    }
  };

  const ensureRunning = () => {
    if (!inViewport || !pageVisible) return;
    if (rafId == null) {
      lastTime = performance.now();
      rafId = requestAnimationFrame(loop);
    }
  };

  const dom = renderer.domElement;
  dom.addEventListener('pointerdown', (e) => {
    isDragging = true;
    lastX = e.clientX;
    lastY = e.clientY;
    velX = 0;
    velY = 0;
    dom.setPointerCapture(e.pointerId);
    container.classList.add('is-dragging');
    ensureRunning();
  });

  dom.addEventListener('pointermove', (e) => {
    if (!isDragging) return;
    const dx = e.clientX - lastX;
    const dy = e.clientY - lastY;
    lastX = e.clientX;
    lastY = e.clientY;
    velY = dx * 0.0075;
    velX = dy * 0.0055;
    targetRotY += velY;
    targetRotX = Math.max(-0.48, Math.min(0.68, targetRotX + velX));
    ensureRunning();
  });

  const endDrag = () => {
    if (!isDragging) return;
    isDragging = false;
    container.classList.remove('is-dragging');
  };
  dom.addEventListener('pointerup', endDrag);
  dom.addEventListener('pointercancel', endDrag);

  const resizeObs = new ResizeObserver(updateSize);
  resizeObs.observe(container);

  const interObs = new IntersectionObserver(
    (entries) => {
      inViewport = Boolean(entries[0]?.isIntersecting);
      if (inViewport) ensureRunning();
    },
    { threshold: 0.05 },
  );
  interObs.observe(container);

  document.addEventListener('visibilitychange', () => {
    pageVisible = !document.hidden;
    if (pageVisible && inViewport) ensureRunning();
  });

  updateSize();
  renderSingleFrame(0.016);
  if (typeof callbacks.onReady === 'function') callbacks.onReady();
  ensureRunning();

  return {
    setMode(mode) {
      currentMode = mode;
      applyPuckModeVisuals();
      if (reduced) {
        const t = getLayerTargets();
        curBottomY = t.bottomY;
        curTopY = t.topY;
        curTopTiltZ = t.topTiltZ;
        renderSingleFrame(0.016);
      } else {
        ensureRunning();
      }
    },
    setExploded(val) {
      exploded = Boolean(val);
      if (reduced) {
        const t = getLayerTargets();
        curBottomY = t.bottomY;
        curTopY = t.topY;
        curCamZ = baseCamZ + (exploded ? 0.72 : 0);
        renderSingleFrame(0.016);
      } else {
        ensureRunning();
      }
    },
    resetView() {
      targetRotY = -0.5;
      targetRotX = 0.12;
      velX = 0;
      velY = 0;
      if (reduced) {
        currentRotY = targetRotY;
        currentRotX = targetRotX;
        renderSingleFrame(0.016);
      } else {
        ensureRunning();
      }
    },
  };
}

/**
 * Streaming Lab 3D Artifact — Physical 32-Sector Block Volume synced 1:1 with HTTP 206 Lab
 */
export function createBlockVolumeScene(container, onBlockClick) {
  if (!container) return null;

  let renderer;
  try {
    renderer = new THREE.WebGLRenderer({
      antialias: true,
      alpha: true,
      preserveDrawingBuffer: true,
      powerPreference: 'high-performance',
    });
  } catch {
    return null;
  }

  const isSoftware = detectSoftwareWebGL(renderer);
  renderer.setPixelRatio(isSoftware ? 1 : Math.min(window.devicePixelRatio || 1, 2));
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.14;
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.domElement.className = 'scene3d-canvas';
  renderer.domElement.setAttribute('aria-hidden', 'true');
  container.appendChild(renderer.domElement);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(32, 1, 0.1, 40);
  camera.position.set(3.85, 4.15, 4.85);
  camera.lookAt(0, 0.08, 0);

  const pmrem = new THREE.PMREMGenerator(renderer);
  const roomEnv = new RoomEnvironment();
  scene.environment = pmrem.fromScene(roomEnv, 0.04).texture;
  roomEnv.dispose();
  pmrem.dispose();

  const keyLight = new THREE.DirectionalLight(0xffffff, 2.0);
  keyLight.position.set(5, 8, 5);
  scene.add(keyLight);

  const rimLight = new THREE.DirectionalLight(0x93c5fd, 1.3);
  rimLight.position.set(-5, 3, -4);
  scene.add(rimLight);

  const root = new THREE.Group();
  scene.add(root);

  const trayMat = new THREE.MeshPhysicalMaterial({
    color: 0x161920,
    metalness: 0.74,
    roughness: 0.32,
    clearcoat: 0.45,
  });
  const tray = new THREE.Mesh(new RoundedBoxGeometry(5.15, 0.24, 2.78, 4, 0.055), trayMat);
  tray.position.y = -0.22;
  root.add(tray);

  // Subtle brushed aluminum side rails on the sector chassis
  const railMat = new THREE.MeshPhysicalMaterial({
    color: 0x9aa4b5,
    metalness: 0.88,
    roughness: 0.24,
  });
  const railGeo = new RoundedBoxGeometry(5.2, 0.06, 0.07, 2, 0.015);
  [-1.38, 1.38].forEach((rz) => {
    const rail = new THREE.Mesh(railGeo, railMat);
    rail.position.set(0, -0.11, rz);
    root.add(rail);
  });

  const shadowPlane = new THREE.Mesh(
    new THREE.PlaneGeometry(6.4, 4.2),
    new THREE.MeshBasicMaterial({
      map: createSoftShadowTexture(true),
      transparent: true,
      depthWrite: false,
    }),
  );
  shadowPlane.rotation.x = -Math.PI / 2;
  shadowPlane.position.y = -0.36;
  scene.add(shadowPlane);

  const blockGeo = new RoundedBoxGeometry(0.49, 0.34, 0.49, 2, 0.045);
  const blocks = [];
  const meshes = [];
  for (let i = 0; i < 32; i += 1) {
    const col = i % 8;
    const row = Math.floor(i / 8);
    const mat = new THREE.MeshStandardMaterial({
      color: 0x242934,
      emissive: 0x000000,
      emissiveIntensity: 0,
      metalness: 0.52,
      roughness: 0.24,
    });
    const mesh = new THREE.Mesh(blockGeo, mat);
    mesh.position.set((col - 3.5) * 0.58, 0.06, (row - 1.5) * 0.58);
    mesh.userData.blockIndex = i;
    root.add(mesh);
    meshes.push(mesh);
    blocks.push({
      index: i,
      mesh,
      mat,
      targetY: 0.06,
      targetScaleY: 0.7,
    });
  }

  const raycaster = new THREE.Raycaster();
  const pointer = new THREE.Vector2();
  const reduced = isReducedMotion();
  let inViewport = false;
  let pageVisible = !document.hidden;
  let rafId = null;
  let lastTime = performance.now();
  let elapsed = 0;
  let hoveredIdx = -1;

  const updateSize = () => {
    const rect = container.getBoundingClientRect();
    const w = Math.max(220, Math.floor(rect.width));
    const h = Math.max(160, Math.floor(rect.height));
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
    renderer.setSize(w, h, false);
    renderFrame(0.016);
  };

  const renderFrame = (dt) => {
    elapsed += dt;
    if (!reduced) {
      root.rotation.y = Math.sin(elapsed * 0.26) * 0.14 - 0.12;
    } else {
      root.rotation.y = -0.14;
    }

    const k = Math.min(1, dt * 9.5);
    blocks.forEach((b) => {
      const hoverBoost = b.index === hoveredIdx ? 0.14 : 0;
      b.mesh.position.y += (b.targetY + hoverBoost - b.mesh.position.y) * k;
      b.mesh.scale.y += (b.targetScaleY - b.mesh.scale.y) * k;
    });

    renderer.render(scene, camera);
  };

  const minFrameMs = isSoftware ? 75 : 0;
  let lastRenderStamp = 0;

  const loop = (now) => {
    rafId = null;
    if (!inViewport || !pageVisible) return;
    if (minFrameMs > 0 && now - lastRenderStamp < minFrameMs) {
      rafId = requestAnimationFrame(loop);
      return;
    }
    lastRenderStamp = now;
    const dt = Math.min(0.05, Math.max(0.001, (now - lastTime) / 1000));
    lastTime = now;
    renderFrame(dt);
    if (!reduced) {
      rafId = requestAnimationFrame(loop);
    }
  };

  const ensureRunning = () => {
    if (!inViewport || !pageVisible) return;
    if (rafId == null) {
      lastTime = performance.now();
      rafId = requestAnimationFrame(loop);
    }
  };

  const hitTest = (e) => {
    const rect = renderer.domElement.getBoundingClientRect();
    pointer.x = ((e.clientX - rect.left) / rect.width) * 2 - 1;
    pointer.y = -((e.clientY - rect.top) / rect.height) * 2 + 1;
    raycaster.setFromCamera(pointer, camera);
    const hits = raycaster.intersectObjects(meshes, false);
    return hits.length > 0 ? hits[0].object.userData.blockIndex : -1;
  };

  renderer.domElement.addEventListener('pointermove', (e) => {
    const idx = hitTest(e);
    if (idx !== hoveredIdx) {
      hoveredIdx = idx;
      renderer.domElement.style.cursor = idx >= 0 ? 'pointer' : 'default';
      if (reduced) renderFrame(0.016);
    }
  });

  renderer.domElement.addEventListener('pointerleave', () => {
    hoveredIdx = -1;
    renderer.domElement.style.cursor = 'default';
    if (reduced) renderFrame(0.016);
  });

  renderer.domElement.addEventListener('click', (e) => {
    const idx = hitTest(e);
    if (idx >= 0 && typeof onBlockClick === 'function') {
      onBlockClick(idx);
    }
  });

  const resizeObs = new ResizeObserver(updateSize);
  resizeObs.observe(container);

  const interObs = new IntersectionObserver(
    (entries) => {
      inViewport = Boolean(entries[0]?.isIntersecting);
      if (inViewport) ensureRunning();
    },
    { threshold: 0.05 },
  );
  interObs.observe(container);

  document.addEventListener('visibilitychange', () => {
    pageVisible = !document.hidden;
    if (pageVisible && inViewport) ensureRunning();
  });

  updateSize();

  return {
    syncBlocks(cachedSet, activeBlock, spanBlocks = []) {
      const spanSet = new Set(spanBlocks);
      blocks.forEach((b) => {
        if (b.index === 0) {
          b.mat.color.setHex(0x38bdf8);
          b.mat.emissive.setHex(0x0284c7);
          b.mat.emissiveIntensity = 0.55;
          b.targetY = 0.24;
          b.targetScaleY = 1.45;
        } else if (b.index === activeBlock || spanSet.has(b.index)) {
          b.mat.color.setHex(0x2563eb);
          b.mat.emissive.setHex(0x1d4ed8);
          b.mat.emissiveIntensity = 0.85;
          b.targetY = 0.34;
          b.targetScaleY = 1.95;
        } else if (cachedSet.has(b.index)) {
          b.mat.color.setHex(0x10b981);
          b.mat.emissive.setHex(0x047857);
          b.mat.emissiveIntensity = 0.45;
          b.targetY = 0.18;
          b.targetScaleY = 1.25;
        } else {
          b.mat.color.setHex(0x242934);
          b.mat.emissive.setHex(0x000000);
          b.mat.emissiveIntensity = 0;
          b.targetY = 0.04;
          b.targetScaleY = 0.65;
        }
        if (reduced) {
          b.mesh.position.y = b.targetY + (b.index === hoveredIdx ? 0.14 : 0);
          b.mesh.scale.y = b.targetScaleY;
        }
      });
      renderFrame(0.016);
      ensureRunning();
    },
  };
}
