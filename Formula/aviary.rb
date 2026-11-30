# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.45'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.45/aviary_v1.0.45_darwin_arm64.tar.gz'
      sha256 '1cbc9e807375262f8448b32a954e93f9981171ba0cf2e5c2b6b4293a2b53cade'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.45/aviary_v1.0.45_darwin_amd64.tar.gz'
      sha256 '06444ba39c358d9333696c54300631cab77f858c6ac082e899187ecf331c9d5b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.45/aviary_v1.0.45_linux_arm64.tar.gz'
      sha256 'a9b026828362414b70a84c273f57b7e027aacfba0e3c698c5e1c1da487b89232'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.45/aviary_v1.0.45_linux_amd64.tar.gz'
      sha256 '1783dd8eea98cc72fefe77c666e5cdf5a593ca5dece082551c0a0026f6c2aeff'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
