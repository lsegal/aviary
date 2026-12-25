# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.306'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.306/aviary_v1.0.306_darwin_arm64.tar.gz'
      sha256 '4bbf1a9a5c6e653efcda43d695d48c212501c7a5b83be7d8d7944151c0064a81'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.306/aviary_v1.0.306_darwin_amd64.tar.gz'
      sha256 'd304d446b8194bf9217cec4c7b3a56389a45b93ae369d9ee1b6a6f95b8f44668'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.306/aviary_v1.0.306_linux_arm64.tar.gz'
      sha256 '1726c432eed9616f882c99a64a35ca24525dcbf80e3395f06bce61efbefeb048'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.306/aviary_v1.0.306_linux_amd64.tar.gz'
      sha256 '3a76bc78dbc0dd69dbbee1cb6e30812e78dd739b961aaa4512b7e0df69de4805'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
