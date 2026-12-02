# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.67'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.67/aviary_v1.0.67_darwin_arm64.tar.gz'
      sha256 '1a16454c3a26e3f2db5f8dd5288466062cd54bd00416c9ecc74918257007ddf1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.67/aviary_v1.0.67_darwin_amd64.tar.gz'
      sha256 '8bb798c230f35cb79b701ce3a9079c5dacdd0646bea1606b77fd96ac29a6c5ce'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.67/aviary_v1.0.67_linux_arm64.tar.gz'
      sha256 '6e9610c693551f30200d1e0ea25aa39d5cd853e85173155de84a9d1d7a20e555'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.67/aviary_v1.0.67_linux_amd64.tar.gz'
      sha256 'd377d1b29c44a4cad5200187a5b2aa74c3fe6c9c04fbe4f1b5a91d118e1ce142'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
