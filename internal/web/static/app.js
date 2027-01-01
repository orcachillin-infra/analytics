// analytics ui — theme persistence only. everything else is rendered
// server-side; htmx swaps the dashboard when the range changes.
(() => {
  const root = document.documentElement;
  const picker = document.getElementById("theme-picker");
  if (picker) {
    picker.value = root.dataset.theme || picker.value;
    picker.addEventListener("change", () => {
      root.dataset.theme = picker.value;
      try {
        localStorage.setItem("analytics.theme", picker.value);
      } catch (e) {}
    });
  }
})();
