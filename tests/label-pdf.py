"""Validate physical PDF pages and rasterize at the target printer resolution."""
import json
import sys
from pathlib import Path
from pypdf import PdfReader
import pypdfium2 as pdfium

filename, width, height, dpi, count = sys.argv[1:]
width, height, dpi, count = float(width), float(height), int(dpi), int(count)
reader = PdfReader(filename)
assert len(reader.pages) == count, (len(reader.pages), count)
for page in reader.pages:
    actual = [float(page.mediabox.width) * 25.4 / 72, float(page.mediabox.height) * 25.4 / 72]
    assert abs(actual[0] - width) < .3 and abs(actual[1] - height) < .3, actual
document = pdfium.PdfDocument(filename)
images = []
for index in range(len(document)):
    page = document[index]
    bitmap = page.render(scale=dpi / 72)
    image = bitmap.to_pil()
    target = str(Path(filename).with_suffix('')) + f'-{index + 1}.png'
    image.save(target)
    images.append(target)
    bitmap.close()
    page.close()
document.close()
print(json.dumps({'pages': count, 'images': images, 'texts': [page.extract_text() for page in reader.pages]}))
