#!/usr/bin/env python3
"""Generate the synthetic chronograph fixtures used by the tests.

Provenance: the Garmin session (20 shots, 12 Dec 2026) is the user's own; its CSV is real.
The .fit and .xlsx here are RECONSTRUCTIONS written to the same shapes, because the originals
were lost; they carry the true numbers (speeds in mm/s, timestamps, the device summary).
The MagnetoSpeed file is a reconstruction of three series whose per-shot values were recorded.
Run: python3 testdata/make-fixtures.py
"""
import struct, zipfile, pathlib, html

OUT = pathlib.Path(__file__).parent

# fps, as the CSV reports them
FPS = [2806.3, 2781.0, 2777.0, 2790.4, 2803.3, 2834.1, 2770.8, 2800.6, 2827.1, 2760.2,
       2809.2, 2801.5, 2806.1, 2784.8, 2788.1, 2808.9, 2807.6, 2795.8, 2804.7, 2802.0]
CLOCK = ["07:50:55", "07:59:18", "08:04:24", "08:10:43", "08:11:30", "08:12:03", "08:30:24",
         "08:30:56", "08:31:30", "08:50:35", "08:50:58", "08:51:20", "09:02:14", "09:02:51",
         "09:03:20", "09:07:16", "09:08:47", "09:11:45", "09:12:59", "09:14:35"]
MM_S = [855368, 847656, 846417, 850499, 854431, 863829, 844530, 853626, 861686, 841297,
        856242, 853899, 855299, 848800, 849827, 856157, 855763, 852147, 854859, 854047]
EPOCH = [1165989055, 1165989558, 1165989864, 1165990243, 1165990290, 1165990323, 1165991424,
         1165991456, 1165991490, 1165992635, 1165992658, 1165992680, 1165993334, 1165993371,
         1165993400, 1165993636, 1165993727, 1165993905, 1165993979, 1165994075]
SUMMARY = dict(start=1165988654, min=841297, max=863829, avg=852819, sd=5264, weight=2500, count=20)

U32, U16, U8 = 0x86, 0x84, 0x82  # endian-explicit bases, as the Xero writes them


def definition(local, global_no, fields):
    b = bytes([0x40 | local, 0x00, 0x00]) + struct.pack('<H', global_no) + bytes([len(fields)])
    for num, size, base in fields:
        b += bytes([num, size, base])
    return b


def data(local, values, fmt):
    return bytes([local]) + struct.pack('<' + fmt, *values)


def make_fit():
    body = b''
    body += definition(0, 387, [(253, 4, U32), (0, 4, U32), (1, 4, U32), (2, 4, U32),
                                (5, 4, U32), (6, 4, U32), (3, 2, U16), (4, 1, U8)])
    body += data(0, [SUMMARY['start'], SUMMARY['min'], SUMMARY['max'], SUMMARY['avg'],
                     SUMMARY['weight'], SUMMARY['sd'], SUMMARY['count'], 1], 'IIIIIIHB')
    body += definition(1, 388, [(253, 4, U32), (0, 4, U32), (1, 2, U16)])
    for i, (ts, v) in enumerate(zip(EPOCH, MM_S), start=1):
        body += data(1, [ts, v, i], 'IIH')

    header = struct.pack('<BBHI', 14, 0x10, 21147, len(body)) + b'.FIT' + struct.pack('<H', 0)
    (OUT / 'garmin-20.fit').write_bytes(header + body)


def make_xlsx():
    rows = [["Rifle session started at 07:44"]]
    rows.append(["#", "Speed (FPS)", "Δ AVG (FPS)", "KE (FT-LB)", "Power Factor (kgr⋅ft/s)",
                 "Time", "Clean Bore", "Cold Bore", "Shot Notes"])
    for i, (f, t) in enumerate(zip(FPS, CLOCK), start=1):
        rows.append([str(i), f"{f:.1f}", "", "", "", t, "", "", ""])
    rows.append([])
    rows += [["AVERAGE SPEED", "2798.0"], ["STD DEV", "17.3"], ["SPREAD", "73.9"],
             ["AVERAGE POWER FACTOR", "699.5"], ["PROJECTILE WEIGHT(GRAINS)", "250.0"],
             ["AVG KINETIC ENERGY", "4345.2"], ["SESSION NOTE", ""]]

    shared, index = [], {}
    def sid(s):
        if s not in index:
            index[s] = len(shared)
            shared.append(s)
        return index[s]

    sheet_rows = []
    for r, row in enumerate(rows, start=1):
        cells = []
        for c, val in enumerate(row):
            col = chr(ord('A') + c)
            cells.append(f'<c r="{col}{r}" t="s"><v>{sid(val)}</v></c>')
        sheet_rows.append(f'<row r="{r}">{"".join(cells)}</row>')

    sheet = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
             '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
             f'<sheetData>{"".join(sheet_rows)}</sheetData></worksheet>')
    sst = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
           '<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
           + ''.join(f'<si><t>{html.escape(s)}</t></si>' for s in shared) + '</sst>')
    wb = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
          '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
          'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
          '<sheets><sheet name="Session" sheetId="1" r:id="rId1"/></sheets></workbook>')
    wb_rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
               '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
               '<Relationship Id="rId1" '
               'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" '
               'Target="worksheets/sheet1.xml"/></Relationships>')
    rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
            '<Relationship Id="rId1" '
            'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" '
            'Target="xl/workbook.xml"/></Relationships>')
    types = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
             '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
             '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
             '<Default Extension="xml" ContentType="application/xml"/>'
             '<Override PartName="/xl/workbook.xml" '
             'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
             '<Override PartName="/xl/worksheets/sheet1.xml" '
             'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
             '<Override PartName="/xl/sharedStrings.xml" '
             'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>'
             '</Types>')

    with zipfile.ZipFile(OUT / 'garmin-20.xlsx', 'w', zipfile.ZIP_DEFLATED) as z:
        z.writestr('[Content_Types].xml', types)
        z.writestr('_rels/.rels', rels)
        z.writestr('xl/workbook.xml', wb)
        z.writestr('xl/_rels/workbook.xml.rels', wb_rels)
        z.writestr('xl/worksheets/sheet1.xml', sheet)
        z.writestr('xl/sharedStrings.xml', sst)


def make_magnetospeed():
    series = [
        ("11", [2670, 2457, 2274, 2635, 2637], 2274, 2670, 2534, "167", 396),
        ("12", [2583, 2584, 2390, 2670, 2660], 2390, 2670, 2577, "112", 280),
        ("13", [2688, 2660, 2688, 2580, 2710, 2669], 2580, 2710, 2665, "45.4", 130),
    ]
    out = []
    for name, shots, mn, mx, avg, sd, es in series:
        out.append(f"Series,{name}, Shots:, {len(shots)}")
        out.append(f"Min,{mn}, Max,{mx}  ")
        out.append(f"Avg,{avg} ,S-D, {sd}  ")
        out.append(f"ES , {es}")
        out.append("")
        out.append("Series,Shot,Speed   ")
        for i, v in enumerate(shots, start=1):
            out.append(f"{name}, {i}, {v}, ft/s   ")
        out.append("----,----,----,---- ")
    (OUT / 'magnetospeed-3series.CSV').write_bytes(("\r\n".join(out) + "\r\n").encode())


if __name__ == '__main__':
    make_fit()
    make_xlsx()
    make_magnetospeed()
    print("wrote garmin-20.fit, garmin-20.xlsx, magnetospeed-3series.CSV")
