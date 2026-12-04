// Decodes PXC2 files with CrossInk's firmware decoder and compares the result with the expected
// local cache bytes. Cases named bad-* must be rejected. Usage: decode DIR NAME...
#include <cstdio>
#include <cstring>
#include <fstream>
#include <iterator>
#include <string>
#include <vector>

#include "PxcV2.h"
using namespace OptimizerFormat;

struct Output : Print {
  std::vector<uint8_t> bytes;
  size_t write(uint8_t b) override {
    bytes.push_back(b);
    return 1;
  }
};

static std::vector<uint8_t> load(const std::string& name) {
  std::ifstream f(name, std::ios::binary);
  return {std::istreambuf_iterator<char>(f), {}};
}

int main(int argc, char** argv) {
  int failures = 0;
  for (int i = 2; i < argc; ++i) {
    const std::string base = std::string(argv[1]) + "/" + argv[i];
    const auto data = load(base + ".pxc2");
    const auto expected = load(base + ".raw");
    Record r;
    strcpy(r.href, "OEBPS/images/test.jpg");
    strcpy(r.pxcHref, "META-INF/crossink/pxc/test.pxc2");
    r.width = u16(data.data() + 8);
    r.height = u16(data.data() + 10);
    r.format = 2;
    r.bytes = data.size();
    r.pixelCrc = u32(data.data() + 24);
    bool ok = valid(r);
    Output out;
    if (ok) {
      // PxcV2Workspace is too large for comfort on the stack; keep it static like the firmware.
      static PxcV2Workspace ws;
      PxcV2 decoder(ws, out, r, r.width, r.height);
      for (size_t at = 0; ok && at < data.size();) {
        const size_t n = std::min<size_t>(509, data.size() - at);
        ok = decoder.write(data.data() + at, n) == n;
        at += n;
      }
      ok = ok && decoder.finish() && out.bytes == expected;
    }
    // Cases named bad-* are corrupted on purpose and must be rejected.
    const bool wantOk = strncmp(argv[i], "bad-", 4) != 0;
    printf("%-20s %s%s\n", argv[i], ok ? "accepted" : "rejected", ok == wantOk ? "" : "  <-- WRONG");
    failures += ok != wantOk;
  }
  return failures ? 1 : 0;
}
