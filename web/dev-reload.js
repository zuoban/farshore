(() => {
  const { page } = document.currentScript.dataset;
  let css = document.currentScript.dataset.css;
  let stylesheet = document.querySelector('link[rel="stylesheet"][href="/app.css"]');

  async function checkForChanges() {
    try {
      const response = await fetch("/_dev/version");
      if (!response.ok) return;
      const version = await response.json();
      if (version.page !== page) {
        location.reload();
      } else if (stylesheet && version.css !== css) {
        const updated = stylesheet.cloneNode();
        updated.href = `/app.css?v=${version.css}`;
        await new Promise((resolve) => {
          updated.onload = () => {
            stylesheet.remove();
            stylesheet = updated;
            css = version.css;
            resolve();
          };
          updated.onerror = () => {
            updated.remove();
            resolve();
          };
          stylesheet.after(updated);
        });
      }
    } catch {
      return;
    } finally {
      setTimeout(checkForChanges, 1000);
    }
  }

  checkForChanges();
})();
