console.log("background caricato");

const NATIVE_HOST_NAME = "file_links_opener";

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  console.log("messaggio ricevuto dal content script:", message);

  if (!message || message.type !== "open-file-link") {
    return false;
  }

  chrome.runtime.sendNativeMessage(
    NATIVE_HOST_NAME,
    {
      request: "P",
      path: message.path,
      opt: message.select ? 1 : 0
    },
    (response) => {
	  console.log("risposta native host:", response);
      console.log("lastError:", chrome.runtime.lastError);
      if (chrome.runtime.lastError) {
        sendResponse({
          ok: false,
          error: chrome.runtime.lastError.message
        });
        return;
      }

      if (!response) {
        sendResponse({
          ok: false,
          error: "Nessuna risposta dal native host"
        });
        return;
      }

      sendResponse({
        ok: response.response === "OK",
        raw: response
      });
    }
  );

  return true;
});