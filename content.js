console.log("content.js attivo su", location.href);

function findFileLinkElement(startNode) {
  let el = startNode;

  while (el && el !== document.documentElement) {
    if (el.tagName === "A" && el.href && el.href.startsWith("file://")) {
      return el;
    }
    el = el.parentElement;
  }

  return null;
}

document.addEventListener(
  "click",
  (event) => {
    const link = findFileLinkElement(event.target);
    if (!link) {
      return;
    }

    event.preventDefault();
    event.stopPropagation();

    chrome.runtime.sendMessage(
      {
        type: "open-file-link",
        path: link.href,
        select: false
      },
      (response) => {
        if (chrome.runtime.lastError) {
          console.error("Errore estensione:", chrome.runtime.lastError.message);
          return;
        }

        if (!response || !response.ok) {
          console.error("Apertura file non riuscita:", response);
        }
      }
    );
  },
  true
);