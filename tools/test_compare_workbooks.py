import tempfile
import unittest
import zipfile
from pathlib import Path

from compare_workbooks import compare_paths, compare_workbook

NS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"


def fixture(path, *, inline=False, value="BUS1", empty_style=2, merge="D5:F5",
            width="13", pane="A10", visibility="visible", style_def=b"<styles/>"):
    text = (f'<c r="A1" t="inlineStr"><is><t>{value}</t></is></c>' if inline else
            '<c r="A1" t="s"><v>0</v></c>')
    sheet = (f'<worksheet xmlns="{NS}"><sheetViews><sheetView workbookViewId="0">'
             f'<pane topLeftCell="{pane}" state="frozen"/></sheetView></sheetViews>'
             f'<cols><col min="1" max="2" width="{width}" customWidth="true"/></cols>'
             f'<sheetData><row r="1">{text}<c r="B1" s="{empty_style}"/></row>'
             '<row r="2"><c r="A2" s="3"><v>0.25</v></c></row></sheetData>'
             f'<mergeCells><mergeCell ref="{merge}"/></mergeCells></worksheet>')
    with zipfile.ZipFile(path, "w") as z:
        z.writestr("xl/workbook.xml", f'<workbook xmlns="{NS}" xmlns:r="{REL}">'
                   f'<sheets><sheet name="Salidas" sheetId="1" state="{visibility}" r:id="rId1"/></sheets></workbook>')
        z.writestr("xl/_rels/workbook.xml.rels", '<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>')
        z.writestr("xl/styles.xml", style_def)
        z.writestr("xl/worksheets/sheet1.xml", sheet)
        if not inline:
            z.writestr("xl/sharedStrings.xml", f'<sst xmlns="{NS}"><si><t>{value}</t></si></sst>')


class CompareWorkbooksTest(unittest.TestCase):
    def test_shared_and_inline_strings_are_equivalent(self):
        with tempfile.TemporaryDirectory() as tmp:
            a, b = Path(tmp) / "a.xlsx", Path(tmp) / "b.xlsx"
            fixture(a)
            fixture(b, inline=True)
            result = compare_workbook(a, b)
            self.assertEqual(result["cell_count"], 3)
            self.assertEqual(result["sheets"], 1)

    def test_each_operational_difference_is_rejected(self):
        cases = [
            ({"value": "BUS2"}, "valores"),
            ({"empty_style": 0}, "valores"),
            ({"merge": "D5:G5"}, "combinaciones"),
            ({"width": "14"}, "anchos"),
            ({"pane": "A11"}, "panes"),
            ({"visibility": "hidden"}, "visibilidad"),
            ({"style_def": b"<styles>different</styles>"}, "estilos"),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            a, b = Path(tmp) / "a.xlsx", Path(tmp) / "b.xlsx"
            fixture(a)
            for options, error in cases:
                with self.subTest(options=options):
                    fixture(b, inline=True, **options)
                    with self.assertRaisesRegex(ValueError, error):
                        compare_workbook(a, b)

    def test_directory_inventory_is_exact(self):
        with tempfile.TemporaryDirectory() as tmp:
            a, b = Path(tmp) / "a", Path(tmp) / "b"
            a.mkdir()
            b.mkdir()
            fixture(a / "same.xlsx")
            fixture(b / "same.xlsx", inline=True)
            self.assertEqual(len(compare_paths(a, b)), 1)
            fixture(b / "extra.xlsx")
            with self.assertRaisesRegex(ValueError, "inventario"):
                compare_paths(a, b)


if __name__ == "__main__":
    unittest.main()
