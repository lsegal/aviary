# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.35'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.35/aviary_v1.0.35_darwin_arm64.tar.gz'
      sha256 '5cdfde364475b6e517bcdb10f4cbc50d5a204ff89aeb48a9f5f409b7693585d2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.35/aviary_v1.0.35_darwin_amd64.tar.gz'
      sha256 '06d1d0157378b9d8525c731d09e8d79ad46acc7b31a9260770d118162c14214a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.35/aviary_v1.0.35_linux_arm64.tar.gz'
      sha256 'd78d3378428069d6a1a6abad0514f3dfc1da0f47e1d8e465f47f090de05e9467'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.35/aviary_v1.0.35_linux_amd64.tar.gz'
      sha256 'e2f95678c5b96d24a0cbab543d8f5aa308271ac247667b1d224270749b6fe35d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
