# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.312'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.312/aviary_v1.0.312_darwin_arm64.tar.gz'
      sha256 'b42bfe36edf6fd942f40924782fa9a3d3b5d32b1857eff9e9bae9e4e14d2f2e0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.312/aviary_v1.0.312_darwin_amd64.tar.gz'
      sha256 'cb3010875126b3bae0799ff82de66e999b8af6554fc2acea754bed16577ea7f9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.312/aviary_v1.0.312_linux_arm64.tar.gz'
      sha256 '52c97919decde0f34a8d400d249871c3a5f345d6efe16013435df5d7ca28a34d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.312/aviary_v1.0.312_linux_amd64.tar.gz'
      sha256 'd8e3317467c41561aa1fd3f612e03a55be94201c682a28e88169472ae1f6d712'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
