# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.230'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.230/aviary_v1.0.230_darwin_arm64.tar.gz'
      sha256 '2ee273c14d607f546dab5660d8b146951444f59bec86ecdca6362b2f0983e160'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.230/aviary_v1.0.230_darwin_amd64.tar.gz'
      sha256 '90274ba0fecc099824c51704eadfeb3d442c058ade163b8bb9c0d61cc42c4065'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.230/aviary_v1.0.230_linux_arm64.tar.gz'
      sha256 '2bcfb30bd38cb68e9b7cca5b00d30783e3af037832b716e6548a32cbd07354c8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.230/aviary_v1.0.230_linux_amd64.tar.gz'
      sha256 '1a704654e447ad77f743b513a7561a69fe7a0d9cdb38f08c71cfe0f1c7b97d9b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
