class Tilepress < Formula
  desc "DESCRIPTION"
  homepage "https://REPO"
  license "Apache-2.0"
  version "FORMULA_VERSION"

  on_macos do
    on_intel do
      url "https://REPO/releases/download/vFORMULA_VERSION/tilepress-FORMULA_VERSION_darwin_amd64.tar.gz"
      sha256 "SHA256_DARWIN_AMD64"
    end

    on_arm do
      url "https://REPO/releases/download/vFORMULA_VERSION/tilepress-FORMULA_VERSION_darwin_arm64.tar.gz"
      sha256 "SHA256_DARWIN_ARM64"
    end
  end

  def install
    bin.install "tilepress"
  end

  test do
    system "#{bin}/tilepress", "--version"
  end
end
