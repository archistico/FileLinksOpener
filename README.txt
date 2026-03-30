1. Compila il programma Go in "flo.exe"
2. Copia "flo.exe" e "file_links_opener.chrome-host.json" in C:\Program Files\File Links Opener\
3. Copia in una cartella i file: manifest.json, background.js, content.js 
4. Copia l'indirizzo della cartella
5. Vai su edge://extensions/ e clicca su "Carica decompressa" nelle estensioni in Chrome da chrome://extensions
6. Copia l'ID reale dell'estensione (clicca su Dettagli) su "file_links_opener.chrome-host.json" es. "chrome-extension://mjghncikmohmicgphcheedhgmfbfneke/"
7. Carica "register_native_host.reg"
8. Nei dettagli dell'estensione abilita "Allow access to file URLs"
9. Trascina sul browser il file test.html e prova a vedere se ti apre l'esplora risorse
