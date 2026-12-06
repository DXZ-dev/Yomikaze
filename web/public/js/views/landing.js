export function renderLanding(root) {
  if (root.firstElementChild?.classList.contains('mk-home')) return;
  root.replaceChildren(document.getElementById('landing-template').content.cloneNode(true));
}
