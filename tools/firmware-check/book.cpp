// Runs a book's optimizer files through CrossInk's own ZIP reader, index validation and PXC2
// decoder, in the order the reader uses them. Usage: book FILE.epub
#include <OptimizerIndex.h>
#include <PxcV2.h>
#include <ZipFile.h>

#include <cstdio>
#include <cstring>
#include <fstream>
#include <iterator>
#include <string>
#include <vector>

using namespace OptimizerFormat;

struct Bytes : Print {
  std::vector<uint8_t> data;
  size_t write(uint8_t b) override {
    data.push_back(b);
    return 1;
  }
};

static int fail(const char* step) {
  printf("FAILED: %s\n", step);
  return 1;
}

int main(int argc, char** argv) {
  std::ifstream f(argv[1], std::ios::binary);
  if (!f.good()) return fail("open book");
  Storage.put("book.epub", {std::istreambuf_iterator<char>(f), {}});

  const char* manifestPath = "META-INF/crossink/optimizer-v1.json";
  const char* indexPath = "META-INF/crossink/optimizer-images-v1.idx";
  const size_t len = strlen(manifestPath);
  ZipFile::EntryTarget target{ZipFile::fnvHash64(manifestPath, len), static_cast<uint16_t>(len), 0, manifestPath};
  ZipFile::EntryIdentity identity;
  if (ZipFile("book.epub").fillEntryIdentities(&target, 1, &identity, 1) < 0) return fail("scan central directory");
  if (!identity.found) return fail("manifest entry not found");
  printf("manifest: crc %08x, %u bytes\n", identity.crc32, identity.uncompressedSize);

  size_t indexSize = 0;
  if (!ZipFile("book.epub").getInflatedFileSize(indexPath, &indexSize)) return fail("index size");
  Bytes index;
  if (!ZipFile("book.epub").readStoredFileToStream(indexPath, index)) return fail("read stored index");
  printf("index: %zu bytes\n", index.data.size());

  struct Ctx {
    std::vector<uint8_t>* d;
  } ctx{&index.data};
  auto readAt = [](void* c, uint32_t off, uint8_t* out, size_t n) {
    auto& d = *static_cast<Ctx*>(c)->d;
    if (off + n > d.size()) return false;
    memcpy(out, d.data() + off, n);
    return true;
  };
  static IndexScratch scratch;
  uint16_t count = 0;
  if (!validateIndex(readAt, &ctx, index.data.size(), identity.crc32, identity.uncompressedSize, scratch, count))
    return fail("validate index");
  printf("index valid: %u records\n", count);

  int failures = 0;
  for (uint16_t i = 0; i < count; ++i) {
    Record r;
    if (!decodeRecord(index.data.data() + 32 + 208 * i, r)) return fail("decode record");
    size_t bytes = 0;
    bool ok = ZipFile("book.epub").getInflatedFileSize(r.pxcHref, &bytes) && bytes == r.bytes;
    Bytes out;
    if (ok) {
      static PxcV2Workspace ws;
      PxcV2 decoder(ws, out, r, r.width, r.height);
      ok = ZipFile("book.epub").readStoredFileToStream(r.pxcHref, decoder) && decoder.finish() &&
           out.data.size() == 4 + size_t((r.width + 3) / 4) * r.height;
    }
    printf("%-34s %4ux%-4u %s\n", r.href, r.width, r.height, ok ? "ok" : "FAILED");
    failures += !ok;
  }
  return failures ? 1 : 0;
}
