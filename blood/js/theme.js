// Sets the theme that this browser chose, before anything is painted. Without one it is today's look.
try {
  let theme = localStorage.getItem("shepherdr.theme");
  if (theme === "blood") localStorage.setItem("shepherdr.theme", theme = "bloodhound"); // its first name
  if (theme) document.documentElement.dataset.theme = theme;
} catch { /* This browser keeps nothing. */ }
