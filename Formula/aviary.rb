# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.24'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.24/aviary_v1.0.24_darwin_arm64.tar.gz'
      sha256 '243d58170d5a45889b7018c2f7ecd3656a64d74807b8222454bf8829230a38a9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.24/aviary_v1.0.24_darwin_amd64.tar.gz'
      sha256 'c195b91426cfc004cad40b3c34285139ec45eae0feff311553fbf6af553f9ada'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.24/aviary_v1.0.24_linux_arm64.tar.gz'
      sha256 'deed22ace386dda071d404a1d5192fa2a368649fd279c3bdd036eb226c8c6674'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.24/aviary_v1.0.24_linux_amd64.tar.gz'
      sha256 '94cb2cac756f896b4dc55213cf5d45566efaa8d112209e3f8f34aea56bc932ee'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
