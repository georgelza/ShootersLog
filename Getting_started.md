# Welcome to ShootersLog

A quick path from an empty logbook to your first results.

1. **Build your rifle.** Open **File ▸ Rifles…** and add your rifle: make/model, calibre, barrel and twist, zero range and, if you like, a photo. The rifle library lives in `rifles/` and is reused in every entry.

2. **Create your first Entry.** Click **+** beside **Entry** (or **File ▸ New Entry**) and enter the date, location and shooter.

3. **Add a Target Page.** Click **+** beside **Target Page**, choose **Paper target** or **Steel / plate**, then enter the distance in metres, then give the target page its label (prefilled `<number> - <distance> m - `; add a comment after the last dash if you like). For a paper Target Page, choose the page photo when prompted. Beneath a paper Target Page you now have **Targets on Page** — use **+** to add each aim on that single sheet, set the reference length, point of aim and mark each impact. Beneath a steel Target Page you have **Plates** — use **+** to add another plate.

4. **Import chronograph files (optional).** Click **+** beside **Chronograph Files** to add CSV, XLSX or FIT files from Garmin, LabRadar or MagnetoSpeed. Their shots appear under **Chronograph Mappings**. ShootersLog also works without a chronograph: paper holes are marked on the page, and steel plates can record shots with the **+** on the **Steel** card or above the shot table.

5. **Set the load for each Target on Page or Plate.** Select the Target on Page or Plate and fill its **Load** card (start by selecting the rifle, previously created at §1, defining the bullet, powder, charge, case and COAL), or you import a load file with **Tools ▸ Import ▸ Load…** (`.csrload`, `.grtload`, QuickLOAD `.dat` or `.slload`), or pick from your configured libraries.
   - If you configured your Preferences, i.e. specified a local install of ChamberSim, GRT, Quickload, then ShootersLog will allow you to select Calibers, Bullets and Powders from dropdowns, otherwise the system runs via manual entry.
   - You can also specify your default unit's to be used per field via Preferences.

6. **Match chronograph shots to targets and hits.**
   - **Paper:** the selected target on the page reads a range of shots (set the first shot in **Chronograph Mappings**); drag a shot row onto a hole in the shot table to link it explicitly, or click a linked shot cell to unlink it. Hover a shot, time or velocity cell to see which chronograph record it reads.
   - **Steel:** click a **Chronograph File**, then tick shots for the selected Plate in **Chronograph Mappings** — or drag a shot onto the plate's shot table. Each row has a **HIT / MISS** toggle. With no chronograph record, use the **+** on the **Steel** card or above the shot table to add a shot row and mark it HIT or MISS; a chronograph record can be linked later by dragging a row onto that shot row.

**This file can be viewed later by navigating to Help/Getting Started**