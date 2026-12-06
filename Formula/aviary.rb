# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.100'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.100/aviary_v1.0.100_darwin_arm64.tar.gz'
      sha256 '10efa47b228df29f4f61e3010c91940c77fc5439827f372c306c18e38d8c6a94'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.100/aviary_v1.0.100_darwin_amd64.tar.gz'
      sha256 '88f67f0138aea49e900a974872e24a2d573988499174e31f78ca1469ff8d753a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.100/aviary_v1.0.100_linux_arm64.tar.gz'
      sha256 'fbcdcc009f16c69a38721816051aaa6081f9e6d718a2c2b53ba0d79abf1aad69'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.100/aviary_v1.0.100_linux_amd64.tar.gz'
      sha256 '4d1c5fcfd977e652d82891e17bf95d339fc8edff35ad6ca8b5692d06e26c1f42'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
