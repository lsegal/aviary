# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.148'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.148/aviary_v1.0.148_darwin_arm64.tar.gz'
      sha256 '881c2c22e83e537ad32300fb98967576a53d615a5e77ae01e2821778597e38e4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.148/aviary_v1.0.148_darwin_amd64.tar.gz'
      sha256 'fa4247452b0ee1042e30738ee36a2963b593846ca003cfd2aaa5fbe1d9129e17'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.148/aviary_v1.0.148_linux_arm64.tar.gz'
      sha256 '5f41028c28cc8578793d9cf3cdc189a930db2fe02f91cda926af08bfceec8484'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.148/aviary_v1.0.148_linux_amd64.tar.gz'
      sha256 '55471ff1f59bf7f235ce5784b798457de8a23258d347ec13c144d19690273786'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
