#!/usr/bin/env python3
"""Strict, read-only semantic comparison for RED-TS XLSX exports.

No downloads or external packages. Shared/inline text is normalized, but
changes to raw values/formulas, style IDs and definitions, worksheet order,
visibility, styled blanks, merges, widths, row attributes or panes fail.
This is not a general-purpose Excel renderer or a visual certification.
"""
import argparse
import hashlib
import json
import posixpath
from pathlib import Path
import sys
import xml.etree.ElementTree as ET
import zipfile

NS = "{http://schemas.openxmlformats.org/spreadsheetml/2006/main}"
REL = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}"


def tag(name):
    return NS + name


def shared_strings(archive):
    try:
        root = ET.fromstring(archive.read("xl/sharedStrings.xml"))
    except KeyError:
        return []
    return ["".join(t.text or "" for t in si.iter(tag("t"))) for si in root]


def sheets(archive):
    rels = {e.attrib["Id"]: e.attrib["Target"] for e in ET.fromstring(
        archive.read("xl/_rels/workbook.xml.rels")
    )}
    root = ET.fromstring(archive.read("xl/workbook.xml"))
    result = []
    for item in root.find(tag("sheets")):
        target = rels[item.attrib[REL + "id"]]
        member = (target.lstrip("/") if target.startswith("/") else
                  posixpath.normpath(posixpath.join("xl", target)))
        result.append((item.attrib["name"], item.attrib.get("state", "visible"), member))
    return result


def normalize_bool(value):
    return {"true": "1", "false": "0"}.get(value, value)


def normalized_sheet(archive, member, strings):
    checksum = hashlib.sha256()
    count = 0
    merges, columns, panes, row_attrs, other = [], {}, [], [], {}
    with archive.open(member) as stream:
        for _, elem in ET.iterparse(stream, events=("end",)):
            if elem.tag == tag("row"):
                row = elem.attrib.get("r")
                extra = {k: normalize_bool(v) for k, v in elem.attrib.items() if k != "r"}
                if extra:
                    row_attrs.append((row, extra))
                for cell in elem.findall(tag("c")):
                    kind = cell.attrib.get("t", "n")
                    style = cell.attrib.get("s", "0")
                    value = cell.findtext(tag("v")) or ""
                    formula = cell.findtext(tag("f")) or ""
                    if kind == "s":
                        value, kind = strings[int(value)], "text"
                    elif kind == "inlineStr":
                        value, kind = "".join(t.text or "" for t in cell.iter(tag("t"))), "text"
                    elif kind == "str":
                        kind = "text"
                    if not value and not formula:
                        if style == "0":
                            continue
                        kind = "empty"
                    checksum.update(json.dumps(
                        (cell.attrib["r"], kind, value, style, formula),
                        ensure_ascii=False, separators=(",", ":")
                    ).encode() + b"\n")
                    count += 1
                elem.clear()
            elif elem.tag == tag("mergeCell"):
                merges.append(elem.attrib["ref"])
            elif elem.tag == tag("col"):
                attrs = {k: (str(float(v)) if k == "width" else normalize_bool(v))
                         for k, v in elem.attrib.items() if k not in ("min", "max")}
                for index in range(int(elem.attrib["min"]), int(elem.attrib["max"]) + 1):
                    columns[index] = attrs
            elif elem.tag == tag("pane"):
                panes.append(elem.attrib)
            elif elem.tag in (tag("sheetFormatPr"), tag("sheetPr"), tag("autoFilter")):
                other[elem.tag] = elem.attrib
    return (checksum.hexdigest(), count, sorted(merges), columns, panes, row_attrs, other)


def compare_workbook(baseline, candidate):
    with zipfile.ZipFile(baseline) as a, zipfile.ZipFile(candidate) as b:
        ia, ib = sheets(a), sheets(b)
        if [(name, state) for name, state, _ in ia] != [(name, state) for name, state, _ in ib]:
            raise ValueError("nombres, orden o visibilidad de hojas diferentes")
        if a.read("xl/styles.xml") != b.read("xl/styles.xml"):
            raise ValueError("definiciones de estilos diferentes")
        sa, sb = shared_strings(a), shared_strings(b)
        count, digest = 0, hashlib.sha256()
        facets = ("valores/formato", "celdas", "combinaciones", "anchos", "panes", "filas", "propiedades")
        for (name, _, pa), (_, _, pb) in zip(ia, ib):
            xa, xb = normalized_sheet(a, pa, sa), normalized_sheet(b, pb, sb)
            if xa != xb:
                changed = ", ".join(f for f, x, y in zip(facets, xa, xb) if x != y)
                raise ValueError(f"hoja {name!r}: diferencias en {changed}")
            count += xa[1]
            digest.update(json.dumps([name, xa[0], xa[1]], ensure_ascii=False).encode())
        return {"sheets": len(ia), "cell_count": count, "digest": digest.hexdigest(),
                "styles_exact": True, "values_styles_merges_widths_panes_equal": True}


def directory_inventory(root):
    return {p.relative_to(root).as_posix(): p for p in root.rglob("*")
            if p.is_file() and p.suffix.lower() in {".xlsx", ".xlsm"}}


def compare_paths(baseline, candidate):
    if baseline.is_dir() and candidate.is_dir():
        a, b = directory_inventory(baseline), directory_inventory(candidate)
        if not a or a.keys() != b.keys():
            raise ValueError("inventario de libros Excel diferente o vacío")
        return [{"file": name, **compare_workbook(a[name], b[name])} for name in sorted(a)]
    if baseline.is_file() and candidate.is_file():
        return [{"file": baseline.name, **compare_workbook(baseline, candidate)}]
    raise ValueError("suministra dos libros o dos directorios existentes")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("candidate", type=Path)
    args = parser.parse_args()
    try:
        for result in compare_paths(args.baseline, args.candidate):
            print(json.dumps(result, ensure_ascii=False))
    except (ValueError, OSError, KeyError, IndexError, ET.ParseError, zipfile.BadZipFile) as exc:
        print(f"Comparación no aprobada: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
