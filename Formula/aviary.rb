# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.98'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.98/aviary_v1.0.98_darwin_arm64.tar.gz'
      sha256 'a975da4466e0a90f2b89dc92624d3ee39847eca77a696f910f333bde35a6692a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.98/aviary_v1.0.98_darwin_amd64.tar.gz'
      sha256 'ce2d9e6aa076b4e676438f85512f1354940ed814099292bc8e14878eb6f5cfb1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.98/aviary_v1.0.98_linux_arm64.tar.gz'
      sha256 'f3284a49fd5549fe94eb724dfd9726f51f84768ca8f2946f19a5604c54fec7f7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.98/aviary_v1.0.98_linux_amd64.tar.gz'
      sha256 '92cb201db460ff5113ce1d91af11314a1e1838cb325bb98cefa7044c5639a067'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
