const save = document.querySelector("nav button");
const statusText = document.querySelector("nav output");

async function makePNG() {
  await document.fonts.ready;
  // Measure the fixed-width paper independently of the reader's viewport.
  const paper = document.querySelector("main").cloneNode(true);
  paper.removeAttribute("class");
  for (const link of paper.querySelectorAll("a")) link.replaceWith(link.textContent);
  const box = document.createElement("div");
  box.style.cssText = "position:fixed;left:-1100px;top:0;width:1080px;visibility:hidden";
  box.append(paper);
  document.body.append(box);
  const width = paper.offsetWidth;
  const height = Math.ceil(paper.getBoundingClientRect().height);
  box.remove();
  if (height > 32767) throw new Error("Paper too tall");

  // Serialize only the static print styles and article DOM into a local SVG.
  const body = document.createElement("body");
  body.lang = "zh-CN";
  body.append(document.querySelector("style").cloneNode(true), paper);
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("width", width);
  svg.setAttribute("height", height);
  const frame = document.createElementNS(svg.namespaceURI, "foreignObject");
  frame.setAttribute("width", width);
  frame.setAttribute("height", height);
  frame.append(body);
  svg.append(frame);
  const image = new Image();
  image.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(new XMLSerializer().serializeToString(svg));
  await image.decode();
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  canvas.getContext("2d").drawImage(image, 0, 0);
  return new Promise((resolve, reject) => canvas.toBlob(blob => blob ? resolve(blob) : reject(), "image/png"));
}

save.addEventListener("click", async () => {
  save.disabled = true;
  save.textContent = "生成中…";
  statusText.textContent = "";
  try {
    const link = document.createElement("a");
    link.download = "dawnprint-" + save.dataset.date + ".png";
    link.href = URL.createObjectURL(await makePNG());
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60000);
  } catch {
    statusText.textContent = "保存失败，请用桌面版 Chrome 或 Edge 重试";
  } finally {
    save.disabled = false;
    save.textContent = "保存长图";
  }
});
