# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.39'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.39/aviary_v1.0.39_darwin_arm64.tar.gz'
      sha256 '2706f44cb09d3e8ef9c871e0edd6b6dcffe47ead9eea2d0353b58a9101de3bfb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.39/aviary_v1.0.39_darwin_amd64.tar.gz'
      sha256 '5697bb283684d88a5a618c048a13878b020e2a130a6cf852ffc3efe998230905'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.39/aviary_v1.0.39_linux_arm64.tar.gz'
      sha256 '0ee622ed4a1fd7c4ba2db814e8c1878379bba11d8634220509d74574fe9ea50d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.39/aviary_v1.0.39_linux_amd64.tar.gz'
      sha256 '57c1f5a1a8f1121104c463119bf14a1678dcc6fbee21f6f65a2f207bfb6e4543'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
